package store

import (
	"reflect"
	"strings"
	"testing"
)

func TestCommandFileRoundTrip(t *testing.T) {
	original := CommandFile{
		Schema:  "./avo.schema.json",
		Version: SchemaVersion,
		Commands: []Command{
			{
				ID:          "mysql-docker",
				Name:        "mysql-docker",
				Description: "Spin up local MySQL container with custom port & volume",
				Tags:        []string{"docker", "db"},
				Template:    "docker run --name {name} -e MYSQL_ROOT_PASSWORD={password} {detached} -p {dest_port}:3306 {volume} mysql:{image_tag}",
				Confirm:     true,
				Params: []Param{
					{
						Key:     "name",
						Label:   "Container Name",
						Type:    ParamTypeText,
						Default: StringDefault("mysql"),
					},
					{
						Key:     "password",
						Type:    ParamTypeText,
						Default: StringDefault("strong-secret-pw"),
					},
					{
						Key:     "dest_port",
						Label:   "Host Port",
						Type:    ParamTypeCombobox,
						Default: StringDefault("3306"),
						Options: []string{"3306", "3307", "13306"},
					},
					{
						Key:     "image_tag",
						Label:   "MySQL Tag",
						Type:    ParamTypeSelect,
						Default: StringDefault("8.4"),
						Options: []string{"8.4", "8.0", "latest"},
					},
					{
						Key:     "detached",
						Label:   "Detached",
						Type:    ParamTypeBoolean,
						Flag:    "-d",
						Default: BoolDefault(true),
					},
					{
						Key:      "volume",
						Label:    "Volume Mount",
						Type:     ParamTypeText,
						Optional: true,
						Flag:     "-v",
						Default:  StringDefault("mysql-vol:/var/lib/mysql"),
					},
				},
			},
			{
				ID:       "ffmpeg-compress",
				Name:     "ffmpeg-compress",
				Template: "ffmpeg -i {input} {scale} {output} 2>&1 && echo done",
				Confirm:  false,
				Params: []Param{
					{
						Key:  "input",
						Type: ParamTypeFile,
					},
					{
						Key:      "scale",
						Type:     ParamTypeSelect,
						Optional: true,
						Format:   "-vf scale={value}",
						Options:  []string{"1080:-2", "720:-2"},
						Default:  StringDefault("1080:-2"),
					},
					{
						Key:     "output",
						Type:    ParamTypeText,
						Default: StringDefault("out.mp4"),
					},
				},
			},
			{
				ID:       "docker-ps-raw",
				Name:     "Docker PS Names",
				Template: `docker ps --format '{{.Names}}\t{{.Status}}' && echo \{literal}`,
				Confirm:  false,
			},
		},
	}

	raw, err := MarshalCommandFile(original)
	if err != nil {
		t.Fatalf("MarshalCommandFile() error = %v", err)
	}

	// Ensure shell operators are not HTML-escaped.
	if strings.Contains(string(raw), `\u003e`) || strings.Contains(string(raw), `\u0026`) {
		t.Fatalf("MarshalCommandFile() HTML-escaped shell characters:\n%s", string(raw))
	}

	decoded, err := UnmarshalCommandFile(raw)
	if err != nil {
		t.Fatalf("UnmarshalCommandFile() error = %v", err)
	}

	if !reflect.DeepEqual(decoded, original) {
		t.Fatalf("round-trip mismatch:\ngot:  %#v\nwant: %#v", decoded, original)
	}
}

func TestBoolDefaultFalsePreserved(t *testing.T) {
	cf := NewCommandFile(Command{
		ID:       "k8s-logs",
		Name:     "k8s-logs",
		Template: "kubectl logs deploy/app {follow}",
		Params: []Param{
			{
				Key:     "follow",
				Type:    ParamTypeBoolean,
				Flag:    "-f",
				Default: BoolDefault(false),
			},
		},
	})

	raw, err := MarshalCommandFile(cf)
	if err != nil {
		t.Fatalf("MarshalCommandFile() error = %v", err)
	}
	if !strings.Contains(string(raw), `"default": false`) {
		t.Fatalf("expected explicit false default in JSON:\n%s", string(raw))
	}

	decoded, err := UnmarshalCommandFile(raw)
	if err != nil {
		t.Fatalf("UnmarshalCommandFile() error = %v", err)
	}
	d := decoded.Commands[0].Params[0].Default
	if !d.IsSet() || !d.IsBool() || d.Bool() {
		t.Fatalf("decoded default = %#v, want set bool false", d)
	}
}

func TestParamHelpers(t *testing.T) {
	req := Param{Key: "port", Type: ParamTypeText}
	if got := req.DisplayLabel(); got != "port" {
		t.Fatalf("DisplayLabel() = %q, want %q", got, "port")
	}
	if !req.IsRequired() {
		t.Fatal("non-optional text param should be required")
	}
	if req.IsToggleable() {
		t.Fatal("non-optional text param should not be toggleable")
	}
	if !req.DefaultEnabled() {
		t.Fatal("non-toggleable param DefaultEnabled() should be true")
	}

	optNoDefault := Param{Key: "env_file", Label: "Env File", Type: ParamTypeFile, Optional: true, Flag: "--env-file"}
	if got := optNoDefault.DisplayLabel(); got != "Env File" {
		t.Fatalf("DisplayLabel() = %q, want %q", got, "Env File")
	}
	if optNoDefault.IsRequired() {
		t.Fatal("optional param should not be required")
	}
	if !optNoDefault.IsToggleable() {
		t.Fatal("optional param should be toggleable")
	}
	if optNoDefault.DefaultEnabled() {
		t.Fatal("optional param without default should start disabled")
	}

	optWithDefault := Param{Key: "vol", Type: ParamTypeText, Optional: true, Flag: "-v", Default: StringDefault("data:/data")}
	if !optWithDefault.DefaultEnabled() {
		t.Fatal("optional param with non-empty default should start enabled")
	}

	boolOn := Param{Key: "detach", Type: ParamTypeBoolean, Flag: "-d", Default: BoolDefault(true)}
	if boolOn.IsRequired() {
		t.Fatal("boolean param should not be required")
	}
	if !boolOn.IsToggleable() || !boolOn.DefaultEnabled() {
		t.Fatal("boolean param with Default=true should be toggleable and enabled")
	}

	boolOff := Param{Key: "follow", Type: ParamTypeBoolean, Flag: "-f"}
	if boolOff.DefaultEnabled() {
		t.Fatal("boolean param without Default should start disabled")
	}
}

func TestUnmarshalStrictErrors(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		wantErr string
	}{
		{
			name:    "unknown root field",
			input:   `{"version": 1, "commands": [], "extra": true}`,
			wantErr: "unknown field",
		},
		{
			name:    "unknown command field",
			input:   `{"version": 1, "commands": [{"id":"a","name":"a","template":"ls","nope":1}]}`,
			wantErr: "unknown field",
		},
		{
			name:    "unknown param field",
			input:   `{"version": 1, "commands": [{"id":"a","name":"a","template":"echo {x}","params":[{"key":"x","type":"text","foo":"bar"}]}]}`,
			wantErr: "unknown field",
		},
		{
			name:    "trailing json content",
			input:   `{"version": 1, "commands": []}{"extra":1}`,
			wantErr: "trailing",
		},
		{
			name:    "numeric default rejected",
			input:   `{"version": 1, "commands": [{"id":"a","name":"a","template":"echo {port}","params":[{"key":"port","type":"text","default":3306}]}]}`,
			wantErr: "default must be a string or boolean",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			_, err := UnmarshalCommandFile([]byte(tc.input))
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %q, want substring %q", err.Error(), tc.wantErr)
			}
		})
	}
}

func TestValidateErrors(t *testing.T) {
	tests := []struct {
		name    string
		cf      CommandFile
		wantErr string
	}{
		{
			name:    "unsupported version",
			cf:      CommandFile{Version: 2},
			wantErr: "unsupported schema version",
		},
		{
			name: "duplicate command id",
			cf: NewCommandFile(
				Command{ID: "dup", Name: "One", Template: "echo 1"},
				Command{ID: "dup", Name: "Two", Template: "echo 2"},
			),
			wantErr: "duplicate id",
		},
		{
			name:    "invalid command id",
			cf:      NewCommandFile(Command{ID: "bad id!", Name: "Bad", Template: "echo 1"}),
			wantErr: "invalid id",
		},
		{
			name:    "empty name",
			cf:      NewCommandFile(Command{ID: "a", Name: "  ", Template: "echo 1"}),
			wantErr: "name must not be empty",
		},
		{
			name:    "empty template",
			cf:      NewCommandFile(Command{ID: "a", Name: "A", Template: ""}),
			wantErr: "template must not be empty",
		},
		{
			name:    "empty tag",
			cf:      NewCommandFile(Command{ID: "a", Name: "A", Template: "ls", Tags: []string{"ops", " "}}),
			wantErr: "tags[1] must not be empty",
		},
		{
			name:    "duplicate tag",
			cf:      NewCommandFile(Command{ID: "a", Name: "A", Template: "ls", Tags: []string{"ops", "ops"}}),
			wantErr: "duplicate tag",
		},
		{
			name: "invalid param key",
			cf: NewCommandFile(Command{
				ID: "a", Name: "A", Template: "echo {1bad}",
				Params: []Param{{Key: "1bad", Type: ParamTypeText}},
			}),
			wantErr: "invalid key",
		},
		{
			name: "duplicate param key",
			cf: NewCommandFile(Command{
				ID: "a", Name: "A", Template: "echo {x}",
				Params: []Param{
					{Key: "x", Type: ParamTypeText},
					{Key: "x", Type: ParamTypeText},
				},
			}),
			wantErr: "duplicate param key",
		},
		{
			name: "invalid param type",
			cf: NewCommandFile(Command{
				ID: "a", Name: "A", Template: "echo {x}",
				Params: []Param{{Key: "x", Type: ParamType("number")}},
			}),
			wantErr: "invalid type",
		},
		{
			name: "flag and format conflict",
			cf: NewCommandFile(Command{
				ID: "a", Name: "A", Template: "echo {x}",
				Params: []Param{{Key: "x", Type: ParamTypeText, Optional: true, Flag: "-x", Format: "-x={value}"}},
			}),
			wantErr: "flag and format",
		},
		{
			name: "format missing value token",
			cf: NewCommandFile(Command{
				ID: "a", Name: "A", Template: "echo {x}",
				Params: []Param{{Key: "x", Type: ParamTypeText, Optional: true, Format: "--flag=fixed"}},
			}),
			wantErr: "must contain {value}",
		},
		{
			name: "boolean missing flag",
			cf: NewCommandFile(Command{
				ID: "a", Name: "A", Template: "docker run {d}",
				Params: []Param{{Key: "d", Type: ParamTypeBoolean}},
			}),
			wantErr: "requires a non-empty flag",
		},
		{
			name: "boolean string default rejected",
			cf: NewCommandFile(Command{
				ID: "a", Name: "A", Template: "docker run {d}",
				Params: []Param{{Key: "d", Type: ParamTypeBoolean, Flag: "-d", Default: StringDefault("true")}},
			}),
			wantErr: "boolean param default must be a boolean",
		},
		{
			name: "select missing options",
			cf: NewCommandFile(Command{
				ID: "a", Name: "A", Template: "echo {env}",
				Params: []Param{{Key: "env", Type: ParamTypeSelect}},
			}),
			wantErr: "requires at least one option",
		},
		{
			name: "select duplicate options",
			cf: NewCommandFile(Command{
				ID: "a", Name: "A", Template: "echo {env}",
				Params: []Param{{Key: "env", Type: ParamTypeSelect, Options: []string{"dev", "dev"}}},
			}),
			wantErr: "duplicate option",
		},
		{
			name: "select default not in options",
			cf: NewCommandFile(Command{
				ID: "a", Name: "A", Template: "echo {env}",
				Params: []Param{{Key: "env", Type: ParamTypeSelect, Options: []string{"dev", "prod"}, Default: StringDefault("staging")}},
			}),
			wantErr: "must be one of options",
		},
		{
			name: "text param with options rejected",
			cf: NewCommandFile(Command{
				ID: "a", Name: "A", Template: "echo {x}",
				Params: []Param{{Key: "x", Type: ParamTypeText, Options: []string{"a"}}},
			}),
			wantErr: "cannot define options",
		},
		{
			name: "text param with bool default rejected",
			cf: NewCommandFile(Command{
				ID: "a", Name: "A", Template: "echo {x}",
				Params: []Param{{Key: "x", Type: ParamTypeText, Default: BoolDefault(true)}},
			}),
			wantErr: "default must be a string",
		},
		{
			name: "undeclared placeholder",
			cf: NewCommandFile(Command{
				ID: "a", Name: "A", Template: "echo {missing}",
			}),
			wantErr: "no matching param definition",
		},
		{
			name: "unused declared param",
			cf: NewCommandFile(Command{
				ID: "a", Name: "A", Template: "echo hi",
				Params: []Param{{Key: "unused", Type: ParamTypeText}},
			}),
			wantErr: "not referenced in template",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := tc.cf.Validate()
			if err == nil {
				t.Fatalf("expected error containing %q, got nil", tc.wantErr)
			}
			if !strings.Contains(err.Error(), tc.wantErr) {
				t.Fatalf("error = %q, want substring %q", err.Error(), tc.wantErr)
			}
		})
	}
}

func TestExtractTemplatePlaceholdersEdgeCases(t *testing.T) {
	tests := []struct {
		tmpl string
		want []string
	}{
		{
			tmpl: `docker ps --format '{{.Names}}\t{{.Status}}'`,
			want: nil,
		},
		{
			tmpl: `kubectl get pods -o go-template='{{range .items}}{{.metadata.name}}{{end}}'`,
			want: nil,
		},
		{
			tmpl: `awk '{print $1}' {file}`,
			want: []string{"file"},
		},
		{
			tmpl: `curl -X POST -d '{"user": "{user}", "count": {count}}' https://{host}/api`,
			want: []string{"user", "count", "host"},
		},
		{
			tmpl: `echo \{escaped} {real}`,
			want: []string{"real"},
		},
	}

	for _, tc := range tests {
		got := extractTemplatePlaceholders(tc.tmpl)
		if !reflect.DeepEqual(got, tc.want) {
			t.Errorf("extractTemplatePlaceholders(%q) = %v, want %v", tc.tmpl, got, tc.want)
		}
	}
}
