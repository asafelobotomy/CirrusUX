package access

import "testing"

func TestParseTransfers(t *testing.T) {
	out := `{"__REALTIME_TIMESTAMP":"1798280000000000","SYSLOG_IDENTIFIER":"internal-sftp","_PID":"10","MESSAGE":"session opened for local user alice from [192.0.2.7]"}
{"__REALTIME_TIMESTAMP":"1798280001000000","SYSLOG_IDENTIFIER":"internal-sftp","_PID":"10","MESSAGE":"close \"/srv/media/a \\\"b\\\".mkv\" bytes read 0 written 2048"}
{"__REALTIME_TIMESTAMP":"1798280002000000","SYSLOG_IDENTIFIER":"internal-sftp","_PID":"10","MESSAGE":"close \"/srv/media/empty\" bytes read 0 written 0"}
{"__REALTIME_TIMESTAMP":"1798280003000000","SYSLOG_IDENTIFIER":"internal-sftp","_PID":"10","MESSAGE":"forced close \"/srv/media/cut.mkv\" bytes read 0 written 5"}
not json
{"__REALTIME_TIMESTAMP":"1798280004000000","SYSLOG_IDENTIFIER":"pure-ftpd","_PID":"11","MESSAGE":"(printer@192.0.2.9) [NOTICE] /srv/scans/page 1.pdf uploaded  (812 bytes, 90.12KB/sec)"}
{"__REALTIME_TIMESTAMP":"1798280005000000","SYSLOG_IDENTIFIER":"pure-ftpd","_PID":"11","MESSAGE":"(printer@192.0.2.9) [INFO] Logout."}
{"__REALTIME_TIMESTAMP":"1798280006000000","SYSLOG_IDENTIFIER":"internal-sftp","_PID":"12","MESSAGE":[99,108,111,115,101,32,34,255,34,32,98,121,116,101,115,32,114,101,97,100,32,55,32,119,114,105,116,116,101,110,32,48]}
`
	got := ParseTransfers(out, 10)
	if len(got) != 4 {
		t.Fatalf("got %d: %+v", len(got), got)
	}
	if x := got[0]; x.Received || x.Bytes != 7 || x.Path != "�" || x.Who != "" {
		t.Errorf("bytes message: %+v", x)
	}
	if x := got[1]; x.Who != "printer" || x.Via != "FTPS" || !x.Received || x.Path != "/srv/scans/page 1.pdf" || x.Bytes != 812 {
		t.Errorf("ftps: %+v", x)
	}
	if x := got[2]; !x.Failed {
		t.Errorf("a cut-off transfer isn't marked: %+v", x)
	}
	if x := got[3]; x.Who != "alice" || x.From != "192.0.2.7" || !x.Received || x.Bytes != 2048 {
		t.Errorf("sftp: %+v", x)
	}
	if got := ParseTransfers(out, 1); len(got) != 1 || got[0].Bytes != 7 {
		t.Errorf("the newest one should be kept: %+v", got)
	}
}

func TestSFTPLogs(t *testing.T) {
	for cmd, want := range map[string]bool{"internal-sftp": false, "internal-sftp -l INFO": true, "/usr/lib/openssh/sftp-server -l verbose": true,
		"internal-sftp -lINFO": true, "internal-sftp -l ERROR": false, "internal-sftp -f AUTH": false} {
		var s SSH
		ApplySSHDConfig(&s, "subsystem sftp "+cmd+"\n")
		if s.SFTPLogs != want || !s.SFTP {
			t.Errorf("%q: %+v", cmd, s)
		}
	}
}
