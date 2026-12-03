package icons

import (
	"reflect"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

// Every Nerd Font symbol must measure one cell, as the layout assumes, and
// every field of both sets must be filled.
func TestSets(t *testing.T) {
	for _, s := range []Set{Nerd, Plain} {
		v := reflect.ValueOf(s)
		for i := 0; i < v.NumField(); i++ {
			name := v.Type().Field(i).Name
			f := v.Field(i)
			var vals []string
			switch f.Kind() {
			case reflect.String:
				vals = []string{f.String()}
			case reflect.Array:
				for j := 0; j < f.Len(); j++ {
					vals = append(vals, f.Index(j).String())
				}
			}
			for _, g := range vals {
				if g == "" {
					t.Errorf("%s.%s is empty", s.Name, name)
				}
				if s.Name == "nerd" && name != "Start" && name != "StartGlyph" && name != "Name" && ansi.StringWidth(g) != 1 {
					t.Errorf("nerd.%s = %q is %d cells wide, want 1", name, g, ansi.StringWidth(g))
				}
			}
		}
	}
}
