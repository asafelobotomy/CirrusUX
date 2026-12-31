package catalogue

import "testing"

func TestLogin(t *testing.T) {
	cat, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	var app App
	for _, a := range cat {
		if a.ID == "picard" {
			app = a
		}
	}
	if app.Login == nil || app.SecretLength(app.Login.Secret) != 24 || app.SecretLength("db") != 40 {
		t.Fatalf("login: %+v", app.Login)
	}
	for _, l := range []Login{
		{Secret: "other"}, {}, {Secret: "web", User: "a b"}, {Secret: "web", User: "a\nb"},
		{Secret: "web", Length: 7}, {Secret: "web", Length: 41},
	} {
		app.Login = &l
		if err := app.Validate(); err == nil {
			t.Errorf("%+v passes", l)
		}
	}
	app.Login = &Login{Secret: "web", Length: 8}
	if err := app.Validate(); err != nil || app.SecretLength("web") != 8 {
		t.Errorf("a short one: %v", err)
	}
}
