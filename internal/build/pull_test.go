package build

import "testing"

func TestPullRequestSetting(t *testing.T) {
	const steps = "steps:\n  - name: a\n    image: node:24\n    commands:\n      - npm update\n"
	p, err := Parse([]byte("artifacts:\n  - package-lock.json\npull_request: true\n" + steps))
	if err != nil || p.PullRequest == nil || p.PullRequest.Name() != "Update dependencies" || !p.PullRequest.Offers("package-lock.json") {
		t.Fatalf("%+v %v", p.PullRequest, err)
	}
	p, err = Parse([]byte("artifacts:\n  - web\npull_request:\n  title: Newer\n  files:\n    - web/package-lock.json\n" + steps))
	if err != nil || p.PullRequest.Name() != "Newer" || p.PullRequest.Offers("web/x") || !p.PullRequest.Offers("web/package-lock.json") {
		t.Fatalf("%+v %v", p.PullRequest, err)
	}
	for _, bad := range []string{
		"pull_request: true\n",
		"artifacts:\n  - web\npull_request: yes please\n",
		"artifacts:\n  - web\npull_request:\n  branch: main\n",
		"artifacts:\n  - web\npull_request:\n  files:\n    - ../x\n",
	} {
		if _, err := Parse([]byte(bad + steps)); err == nil {
			t.Errorf("accepted %q", bad)
		}
	}
}
