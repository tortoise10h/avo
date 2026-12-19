package store

import "testing"

func TestDeriveName(t *testing.T) {
	tests := []struct {
		name string
		raw  string
		want string
	}{
		{
			name: "docker run with flags",
			raw:  "docker run --name mysql -d -p 3306:3306 mysql:8.4",
			want: "docker-run",
		},
		{
			name: "docker compose subcommand",
			raw:  "docker compose up -d",
			want: "docker-compose",
		},
		{
			name: "kubectl logs",
			raw:  "kubectl logs -n prod deploy/payments-api --tail=200",
			want: "kubectl-logs",
		},
		{
			name: "curl starting with flag",
			raw:  `curl -s -H "Authorization: Bearer $API_TOKEN" -X POST https://api.staging.io/v1/jobs`,
			want: "curl",
		},
		{
			name: "curl starting with url",
			raw:  "curl https://api.example.com/v1/health",
			want: "curl",
		},
		{
			name: "ffmpeg with input flag",
			raw:  "ffmpeg -i ./demo.mov -vf scale=1080:-2 out.mp4",
			want: "ffmpeg",
		},
		{
			name: "ssh with host alias",
			raw:  "ssh prod-bastion",
			want: "ssh-prod-bastion",
		},
		{
			name: "ssh with user at host",
			raw:  "ssh ubuntu@10.0.0.5",
			want: "ssh",
		},
		{
			name: "pg_dump preserves underscore",
			raw:  "pg_dump -Fc -h db.internal app > backup.dump",
			want: "pg_dump",
		},
		{
			name: "leading env assignment skipped",
			raw:  "AWS_PROFILE=prod aws s3 sync ./dist s3://bucket",
			want: "aws-s3",
		},
		{
			name: "env wrapper and full binary path",
			raw:  "env -u DEBUG FOO=bar /opt/homebrew/bin/kubectl get pods -A",
			want: "kubectl-get",
		},
		{
			name: "sudo wrapper skipped when no sudo flags",
			raw:  "sudo systemctl restart nginx",
			want: "systemctl-restart",
		},
		{
			name: "script path uses base filename",
			raw:  "./scripts/deploy.sh prod",
			want: "deploy.sh-prod",
		},
		{
			name: "quoted argument is not treated as subcommand",
			raw:  `echo "hello world"`,
			want: "echo",
		},
		{
			name: "path argument is not treated as subcommand",
			raw:  "python3 scripts/migrate.py --dry-run",
			want: "python3",
		},
		{
			name: "empty input",
			raw:  "   \t\n  ",
			want: "",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := DeriveName(tc.raw); got != tc.want {
				t.Errorf("DeriveName(%q) = %q, want %q", tc.raw, got, tc.want)
			}
		})
	}
}

func TestSlugifyID(t *testing.T) {
	tests := []struct {
		in   string
		want string
	}{
		{"Trigger Staging Job", "trigger-staging-job"},
		{"  My_Cmd.v2!  ", "my_cmd.v2"},
		{"---leading.and.trailing---", "leading.and.trailing"},
		{"foo   bar---baz", "foo-bar-baz"},
		{"foo. bar", "foo.bar"},
		{"日本語のみ", ""},
		{"!!!", ""},
		{"", ""},
	}

	for _, tc := range tests {
		if got := SlugifyID(tc.in); got != tc.want {
			t.Errorf("SlugifyID(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestUniqueID(t *testing.T) {
	existing := []Command{
		{ID: "docker-run"},
		{ID: "docker-run-2"},
		{ID: "command"},
	}

	if got := UniqueID("docker-run", existing); got != "docker-run-3" {
		t.Fatalf("UniqueID(docker-run) = %q, want docker-run-3", got)
	}
	if got := UniqueID("kubectl-logs", existing); got != "kubectl-logs" {
		t.Fatalf("UniqueID(kubectl-logs) = %q, want kubectl-logs", got)
	}
	if got := UniqueID("!!!", existing); got != "command-2" {
		t.Fatalf("UniqueID(!!!) = %q, want command-2", got)
	}
}
