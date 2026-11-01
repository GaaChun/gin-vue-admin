package model

import (
	"encoding/json"
	"testing"
)

func TestDeletionFlagSupportsSQLBooleanRepresentations(t *testing.T) {
	for _, test := range []struct {
		name  string
		input interface{}
		want  bool
	}{
		{"integer false", int64(0), false},
		{"integer true", int64(1), true},
		{"boolean false", false, false},
		{"boolean true", true, true},
		{"bytes false", []byte("0"), false},
		{"bytes true", []byte("1"), true},
		{"string true", "true", true},
		{"null", nil, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			var flag DeletionFlag
			if err := flag.Scan(test.input); err != nil {
				t.Fatal(err)
			}
			if bool(flag) != test.want {
				t.Fatalf("flag=%v want=%v", flag, test.want)
			}
			value, err := flag.Value()
			if err != nil || value != test.want {
				t.Fatalf("SQL value=%#v err=%v", value, err)
			}
			encoded, err := json.Marshal(flag)
			if err != nil || string(encoded) != map[bool]string{false: "false", true: "true"}[test.want] {
				t.Fatalf("JSON=%s err=%v", encoded, err)
			}
		})
	}
	var flag DeletionFlag
	if err := flag.Scan("not-a-boolean"); err == nil {
		t.Fatal("invalid SQL deletion marker accepted")
	}
}
