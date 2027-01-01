package formatid

import (
	"encoding/json"
	"errors"
	"testing"
)

type formatDoc struct {
	Format ID     `json:"format"`
	Name   string `json:"name,omitempty"`
}

func TestString(t *testing.T) {
	cases := []struct {
		name string
		id   ID
		want string
	}{
		{"zero", ID{}, ""},
		{"legacy one", Legacy(1), "-1"},
		{"legacy two", Legacy(2), "-2"},
		{"named", ID{Family: "cherenkov", Version: 1}, "cherenkov-1"},
		{"named two digits", ID{Family: "cherenkov", Version: 12}, "cherenkov-12"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := tc.id.String(); got != tc.want {
				t.Errorf("String() = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestMarshal(t *testing.T) {
	cases := []struct {
		name string
		id   ID
		want string
	}{
		{"zero", ID{}, "0"},
		{"legacy", Legacy(2), "2"},
		{"named", ID{Family: "cherenkov", Version: 1}, `"cherenkov-1"`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			data, err := json.Marshal(tc.id)
			if err != nil {
				t.Fatalf("Marshal: %v", err)
			}
			if string(data) != tc.want {
				t.Errorf("Marshal = %s, want %s", data, tc.want)
			}
		})
	}

	if _, err := json.Marshal(ID{Family: "Bad", Version: 1}); err == nil {
		t.Error("Marshal accepted an invalid family")
	}
	if _, err := json.Marshal(ID{Family: "cherenkov", Version: 0}); err == nil {
		t.Error("Marshal accepted version 0")
	}
}

func TestUnmarshalValid(t *testing.T) {
	cases := []struct {
		name string
		data string
		want ID
	}{
		{"positive number", `{"format":2}`, Legacy(2)},
		{"zero number", `{"format":0}`, ID{}},
		{"negative number", `{"format":-3}`, ID{}},
		{"null", `{"format":null}`, ID{}},
		{"absent", `{}`, ID{}},
		{"named", `{"format":"cherenkov-1"}`, ID{Family: "cherenkov", Version: 1}},
		{"named multi digit", `{"format":"ab-10"}`, ID{Family: "ab", Version: 10}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got formatDoc
			if err := json.Unmarshal([]byte(tc.data), &got); err != nil {
				t.Fatalf("Unmarshal: %v", err)
			}
			if got.Format != tc.want {
				t.Errorf("Format = %#v, want %#v", got.Format, tc.want)
			}
		})
	}
}

func TestUnmarshalInvalid(t *testing.T) {
	cases := []struct {
		name string
		data string
	}{
		{"quoted one", `{"format":"1"}`},
		{"quoted minus one", `{"format":"-1"}`},
		{"empty text", `{"format":""}`},
		{"uppercase family", `{"format":"Che-1"}`},
		{"digits in family", `{"format":"che1-1"}`},
		{"underscore in family", `{"format":"che_1-1"}`},
		{"version zero", `{"format":"che-0"}`},
		{"leading zero", `{"format":"che-01"}`},
		{"negative named", `{"format":"che--1"}`},
		{"missing version", `{"format":"che"}`},
		{"missing family", `{"format":"-1a"}`},
		{"trailing text", `{"format":"che-1x"}`},
		{"decimal", `{"format":1.5}`},
		{"decimal zero", `{"format":1.0}`},
		{"exponent", `{"format":1e2}`},
		{"bool", `{"format":true}`},
		{"object", `{"format":{}}`},
		{"array", `{"format":[]}`},
		{"overflow", `{"format":"che-999999999999999999999999"}`},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			var got formatDoc
			err := json.Unmarshal([]byte(tc.data), &got)
			if err == nil {
				t.Fatalf("Unmarshal accepted %s as %#v", tc.data, got.Format)
			}
			var invalid *InvalidError
			if !errors.As(err, &invalid) {
				t.Errorf("error = %T %v, want *InvalidError", err, err)
			}
		})
	}
}

func TestOrderWithInjectedFamilies(t *testing.T) {
	if err := RegisterFamily("alpha", "cherenkov"); err != nil {
		t.Fatal(err)
	}
	if err := RegisterFamily("beta", "alpha"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		UnregisterFamily("beta")
		UnregisterFamily("alpha")
	})

	if !KnownFamily("") || !KnownFamily("alpha") || !KnownFamily("beta") {
		t.Fatal("registered families are not known")
	}
	if KnownFamily("gamma") {
		t.Fatal("unregistered family is known")
	}
	if pred, ok := Predecessor("beta"); !ok || pred != "alpha" {
		t.Errorf("Predecessor(beta) = %q/%v, want alpha/true", pred, ok)
	}
	if pred, ok := Predecessor("cherenkov"); !ok || pred != "" {
		t.Errorf("Predecessor(cherenkov) = %q/%v, want empty/true", pred, ok)
	}
	if !KnownFamily("cherenkov") {
		t.Error("the cherenkov family is not registered")
	}
	if _, ok := Predecessor(""); ok {
		t.Error("the numeric family reported a predecessor")
	}

	ordered := []ID{
		Legacy(1),
		Legacy(2),
		{Family: "cherenkov", Version: 1},
		{Family: "alpha", Version: 1},
		{Family: "alpha", Version: 2},
		{Family: "beta", Version: 1},
	}
	for i := range ordered {
		for j := range ordered {
			got := Compare(ordered[i], ordered[j])
			want := 0
			if i < j {
				want = -1
			} else if i > j {
				want = 1
			}
			if got != want {
				t.Errorf("Compare(%s, %s) = %d, want %d",
					ordered[i].String(), ordered[j].String(), got, want)
			}
		}
	}

	if err := RegisterFamily("alpha", ""); err == nil {
		t.Error("RegisterFamily accepted a duplicate")
	}
	if err := RegisterFamily("gamma", "missing"); err == nil {
		t.Error("RegisterFamily accepted an unknown predecessor")
	}
	if err := RegisterFamily("gamma", ""); err == nil {
		t.Error("RegisterFamily accepted a second successor of the numeric family")
	}
	if err := RegisterFamily("Bad", "alpha"); err == nil {
		t.Error("RegisterFamily accepted an invalid family name")
	}
}
