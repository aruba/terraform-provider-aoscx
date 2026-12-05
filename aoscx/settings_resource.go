package aoscx

import (
	"context"
	"fmt"
	"sort"

	"github.com/aruba/aoscxgo"

	"github.com/hashicorp/terraform-plugin-sdk/v2/diag"
	"github.com/hashicorp/terraform-plugin-sdk/v2/helper/schema"
)

// Helpers for the resources whose attributes are a table of roleAttribute
// (port access role, AAA, port access). The attributes are sent to aoscxgo as
// a Settings map: a value sets the attribute, nil clears it, and an attribute
// that is not in the map is left unchanged.

func roleList(key, description string) roleAttribute {
	return roleAttribute{key: key, schema: &schema.Schema{
		Type:        schema.TypeList,
		Optional:    true,
		Elem:        &schema.Schema{Type: schema.TypeString},
		Description: description,
	}}
}

func roleMap(key, description string) roleAttribute {
	return roleAttribute{key: key, schema: &schema.Schema{
		Type:        schema.TypeMap,
		Optional:    true,
		Elem:        &schema.Schema{Type: schema.TypeInt},
		Description: description,
	}}
}

func roleSecret(key, description string) roleAttribute {
	return roleAttribute{key: key, writeOnly: true, schema: &schema.Schema{
		Type:        schema.TypeString,
		Optional:    true,
		Sensitive:   true,
		Description: description + " The switch does not return it, so it is only sent when it is set.",
	}}
}

// serverDefaults makes the attributes that are not secrets Optional+Computed,
// and only sent when configured. It is used for the objects whose attributes
// all have a value on the switch by default.
func serverDefaults(attributes []roleAttribute) []roleAttribute {
	result := make([]roleAttribute, len(attributes))
	for i, a := range attributes {
		if !a.writeOnly {
			a.schema.Computed = true
			a.serverDefault = true
		}
		result[i] = a
	}
	return result
}

// settingsFromData builds the Settings map. The attributes that are not set
// are cleared on the switch, except the ones the switch gives a value, which
// are only sent when configured.
func settingsFromData(d *schema.ResourceData, attributes []roleAttribute) map[string]interface{} {
	settings := map[string]interface{}{}
	for _, a := range attributes {
		if (a.serverDefault || a.writeOnly) && !isConfigured(d, a.key) {
			continue
		}
		switch a.schema.Type {
		case schema.TypeString:
			if value := d.Get(a.key).(string); value != "" {
				settings[a.key] = value
			} else if !a.writeOnly {
				settings[a.key] = nil
			}
		case schema.TypeInt:
			if value := d.Get(a.key).(int); value != 0 {
				settings[a.key] = value
			} else {
				settings[a.key] = nil
			}
		case schema.TypeBool:
			settings[a.key] = d.Get(a.key).(bool)
		case schema.TypeSet:
			if a.schema.Elem.(*schema.Schema).Type == schema.TypeInt {
				numbers := []int{}
				for _, item := range d.Get(a.key).(*schema.Set).List() {
					numbers = append(numbers, item.(int))
				}
				sort.Ints(numbers)
				settings[a.key] = numbers
			} else {
				settings[a.key] = setToSortedStrings(d.Get(a.key).(*schema.Set))
			}
		case schema.TypeList:
			items := []string{}
			for _, item := range d.Get(a.key).([]interface{}) {
				items = append(items, item.(string))
			}
			settings[a.key] = items
		case schema.TypeMap:
			items := map[string]int{}
			for name, item := range d.Get(a.key).(map[string]interface{}) {
				items[name] = item.(int)
			}
			settings[a.key] = items
		}
	}
	return settings
}

// settingsToData stores the Settings map that was read from the switch.
func settingsToData(d *schema.ResourceData, attributes []roleAttribute, settings map[string]interface{}) {
	for _, a := range attributes {
		if a.writeOnly {
			continue
		}
		value, found := settings[a.key]
		if !found {
			switch a.schema.Type {
			case schema.TypeString:
				value = ""
			case schema.TypeInt:
				value = 0
			case schema.TypeBool:
				if a.serverDefault {
					continue
				}
				value = false
			case schema.TypeSet, schema.TypeList:
				value = []interface{}{}
			case schema.TypeMap:
				value = map[string]interface{}{}
			}
		}
		switch typed := value.(type) {
		case []int:
			items := []interface{}{}
			for _, number := range typed {
				items = append(items, number)
			}
			value = items
		case []string:
			if a.schema.Type == schema.TypeSet {
				value = stringsToSet(typed)
			} else {
				items := []interface{}{}
				for _, text := range typed {
					items = append(items, text)
				}
				value = items
			}
		case map[string]int:
			items := map[string]interface{}{}
			for name, number := range typed {
				items[name] = number
			}
			value = items
		}
		d.Set(a.key, value)
	}
}

// settingsResource describes a resource made of identity attributes and a
// table of settings.
type settingsResource struct {
	description string
	label       string
	identity    map[string]*schema.Schema
	attributes  []roleAttribute
	// id returns the ID of the resource from its identity attributes.
	id func(d *schema.ResourceData) string
	// create is nil for the objects that always exist: the settings are updated.
	create func(sw *aoscxgo.Client, d *schema.ResourceData, settings map[string]interface{}) error
	update func(sw *aoscxgo.Client, d *schema.ResourceData, settings map[string]interface{}) error
	// read returns the settings of the object, or an error when it does not exist.
	read   func(sw *aoscxgo.Client, d *schema.ResourceData) (map[string]interface{}, error)
	delete func(sw *aoscxgo.Client, d *schema.ResourceData) error
	// importID sets the identity attributes from the import ID.
	importID func(d *schema.ResourceData, id string) error
}

func (r settingsResource) resource() *schema.Resource {
	attributes := map[string]*schema.Schema{}
	for key, s := range r.identity {
		attributes[key] = s
	}
	for _, a := range r.attributes {
		attributes[a.key] = a.schema
	}
	res := &schema.Resource{
		Description:   r.description,
		CreateContext: r.createContext,
		ReadContext:   r.readContext,
		DeleteContext: r.deleteContext,
		Schema:        attributes,
		Importer: &schema.ResourceImporter{
			StateContext: func(ctx context.Context, d *schema.ResourceData, m interface{}) ([]*schema.ResourceData, error) {
				if d.Id() == "" {
					return nil, fmt.Errorf("an import ID is required")
				}
				if err := r.importID(d, d.Id()); err != nil {
					return nil, err
				}
				return []*schema.ResourceData{d}, nil
			},
		},
	}
	// Terraform rejects an Update when every attribute forces a new resource.
	if len(r.attributes) > 0 {
		res.UpdateContext = r.updateContext
	}
	return res
}

func (r settingsResource) createContext(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	var diags diag.Diagnostics
	sw := m.(*aoscxgo.Client)
	settings := settingsFromData(d, r.attributes)
	id := r.id(d)

	if r.create == nil {
		if err := r.update(sw, d, settings); err != nil {
			return diag.Errorf("Error in Configuring %s: %s", r.label, err)
		}
	} else if err := r.create(sw, d, settings); err != nil {
		if _, readErr := r.read(sw, d); readErr != nil {
			return diag.Errorf("Error in Creating %s %s: %s", r.label, id, err)
		}
		diags = append(diags, diag.Diagnostic{
			Severity: diag.Warning,
			Summary:  r.label + " Already Existing",
			Detail:   id,
		})
		if err = r.update(sw, d, settings); err != nil {
			return append(diags, diag.Errorf("Error in Updating %s %s: %s", r.label, id, err)...)
		}
	}
	d.SetId(id)
	return append(diags, r.readContext(ctx, d, m)...)
}

func (r settingsResource) readContext(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	settings, err := r.read(m.(*aoscxgo.Client), d)
	if err != nil {
		d.SetId("")
		return notFoundWarning(r.label + " Not Found")
	}
	settingsToData(d, r.attributes, settings)
	return nil
}

func (r settingsResource) updateContext(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	if err := r.update(m.(*aoscxgo.Client), d, settingsFromData(d, r.attributes)); err != nil {
		return diag.Errorf("Error in Updating %s %s: %s", r.label, d.Id(), err)
	}
	return r.readContext(ctx, d, m)
}

func (r settingsResource) deleteContext(ctx context.Context, d *schema.ResourceData, m interface{}) diag.Diagnostics {
	if r.delete != nil {
		if err := r.delete(m.(*aoscxgo.Client), d); err != nil {
			return diag.Errorf("Error in Deleting %s %s: %s", r.label, d.Id(), err)
		}
	}
	d.SetId("")
	return nil
}
