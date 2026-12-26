package redact

import "testing"

// Passwords inside commands and addresses, as a failed command quotes them.
func TestSecretsInCommands(t *testing.T) {
	for in, want := range map[string]string{
		"restic --password hunter2 -v":                "restic --password [secret] -v",
		"tool --db-token 'a b' run":                   "tool --db-token [secret] run",
		"git clone https://ana:hunter2@example.com/x": "git clone https://ana:[secret]@example.com/x",
		"curl -s -u ana:hunter2 http://homeserver/":   "curl -s -u ana:[secret] http://homeserver/",
		"mysqldump -uroot -phunter2 db":               "mysqldump -uroot -p[secret] db",
		"sshpass -p'a b' ssh ana@homeserver":          "sshpass -p[secret] ssh ana@homeserver",
		// Not secrets.
		"docker run -u 1000:1000 -p8080:80 app":  "docker run -u 1000:1000 -p8080:80 app",
		"tool --password --verbose":              "tool --password --verbose",
		"see http://homeserver:8064/a and a@b.c": "see http://homeserver:8064/a and a@b.c",
	} {
		if got := Secrets(in); got != want {
			t.Errorf("%q became %q, want %q", in, got, want)
		}
	}
}
