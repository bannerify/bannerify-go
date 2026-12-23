package bannerify

import "encoding/json"

// MarshalJSON sends TableColumns as "columns" when it is set.
func (m Modification) MarshalJSON() ([]byte, error) {
	type plain Modification
	if m.TableColumns == nil {
		return json.Marshal(plain(m))
	}
	return json.Marshal(struct {
		plain
		Columns []TableColumn `json:"columns"`
	}{plain(m), m.TableColumns})
}

// ModificationHeightMode is the type of Modification.HeightMode.
//
// Deprecated: the API ignores the field.
type ModificationHeightMode string

// ModificationTheme is the type of Modification.Theme.
//
// Deprecated: the API ignores the field.
type ModificationTheme string

// ModificationWidthMode is the type of Modification.WidthMode.
//
// Deprecated: the API ignores the field.
type ModificationWidthMode string

// Deprecated: the API ignores the fields that take these values.
const (
	ModificationHeightModeAdaptive ModificationHeightMode = "adaptive"
	ModificationHeightModeStandard ModificationHeightMode = "standard"

	ARCO     ModificationTheme = "ARCO"
	BRIGHT   ModificationTheme = "BRIGHT"
	DEFAULT  ModificationTheme = "DEFAULT"
	NONE     ModificationTheme = "NONE"
	SIMPLIFY ModificationTheme = "SIMPLIFY"

	ModificationWidthModeAdaptive ModificationWidthMode = "adaptive"
	ModificationWidthModeStandard ModificationWidthMode = "standard"
)
