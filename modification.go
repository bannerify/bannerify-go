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
