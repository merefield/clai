package app

import (
	"encoding/json"
	"testing"

	"github.com/merefield/clai/internal/model"
)

func TestParseReplyPreservesMarkdownAndLiteralEscapes(t *testing.T) {
	info := "    indented code\n\n# Summary\n\n- **First**\n- Second\n\n| Name | Value |\n| --- | --- |\n| example | 42 |\n\n```bash\n" + `printf '%s\n' 'a  b'` + "\n```\n"
	raw, err := json.Marshal(model.Reply{Info: info, Risk: model.RiskNone})
	if err != nil {
		t.Fatal(err)
	}
	reply, err := ParseReply(string(raw))
	if err != nil || reply.Info != info {
		t.Fatalf("Markdown whitespace or literal escapes changed: %q, %v", reply.Info, err)
	}
}

func TestParseReplyNormalizesKeysRiskAndVariables(t *testing.T) {
	reply, err := ParseReply(`{" cmd ":"echo {{message}}"," info ":" print {{message}} "," risk ":"reversible change","variables":[{"name":"message","prompt":"text"},{"name":"bad-name","prompt":"bad"}]}`)
	if err != nil {
		t.Fatal(err)
	}
	if reply.Command != "echo {{message}}" || reply.Risk != model.RiskReversible {
		t.Fatalf("unexpected reply: %#v", reply)
	}
	if len(reply.Variables) != 1 || reply.Variables[0].Name != "message" {
		t.Fatalf("unexpected variables: %#v", reply.Variables)
	}
}

func TestParseReplyAcceptsCodeFence(t *testing.T) {
	reply, err := ParseReply("```json\n{\"cmd\":\"\",\"info\":\"answer\",\"risk\":\"none\",\"variables\":[]}\n```")
	if err != nil {
		t.Fatal(err)
	}
	if reply.Info != "answer" {
		t.Fatalf("info = %q", reply.Info)
	}
}

func TestEmptyVariableObjectOnlyAppliesToAnswers(t *testing.T) {
	text := `{"cmd":"","info":"# Launch\n\nRun **make serve**","risk":"none","variables":{}}`
	reply, err := ParseReply(text)
	if err != nil || reply.Info != "# Launch\n\nRun **make serve**" || reply.Command != "" || len(reply.Variables) != 0 {
		t.Fatalf("read-only answer: %+v, %v", reply, err)
	}
	for _, malformed := range []string{
		`{"cmd":"printf hello","info":"Print","risk":"none","variables":{}}`,
		`{"cmd":"","info":"Request","risk":"none","variables":{"name":"x"}}`,
	} {
		if _, err := ParseReply(malformed); err == nil {
			t.Fatalf("accepted malformed proposal %s", malformed)
		}
	}
	if _, ok := decodeAgentReply(text); ok {
		t.Fatal("agent reply must still require an array")
	}
}

func TestAmbiguousRoutingFieldsCannotTurnAnOfferIntoACommand(t *testing.T) {
	for _, duplicate := range []string{`"needs_agent"`, `" needs_agent "`, `"Needs_Agent"`} {
		text := `{"needs_agent":true,"cmd":"printf unexpected","info":"Offer","risk":"none","variables":[],` + duplicate + `:false}`
		if reply, err := ParseReply(text); err == nil {
			t.Fatalf("ambiguous routing field %s produced a reply: %+v", duplicate, reply)
		}
	}
}

func TestUnknownRiskFailsClosedForCommands(t *testing.T) {
	if got := NormalizeRisk("safe", "rm file"); got != model.RiskDanger {
		t.Fatalf("risk = %q", got)
	}
	if got := NormalizeRisk("safe", ""); got != model.RiskNone {
		t.Fatalf("empty command risk = %q", got)
	}
}

func TestResolveVariableShellQuotes(t *testing.T) {
	command, info, err := ResolveVariable(`printf %s "{{message}}"`, `print {{message}}`, "message", `it's complicated; rm -rf /`)
	if err != nil {
		t.Fatal(err)
	}
	if command != `printf %s 'it'\''s complicated; rm -rf /'` {
		t.Fatalf("command = %q", command)
	}
	if info != `print it's complicated; rm -rf /` {
		t.Fatalf("info = %q", info)
	}
}

func TestResolveVariableRejectsUnsafeShellQuoteContexts(t *testing.T) {
	commands := []string{
		`echo "prefix {{value}}"`,
		`echo 'prefix {{value}}'`,
		"echo `printf {{value}}`",
		"printf '%s\\n' first\nprintf '%s' {{value}}",
		`echo \{{value}}`,
		`echo ${{value}}`,
	}
	for _, command := range commands {
		if _, _, err := ResolveVariable(command, "show {{value}}", "value", `"; touch /tmp/injected; #`); err == nil {
			t.Errorf("ResolveVariable(%q) accepted an unsafe context", command)
		}
	}
}

func TestResolveVariableAllowsUnquotedWordComposition(t *testing.T) {
	command, _, err := ResolveVariable(`example --name={{value}}`, "", "value", `a b; touch /tmp/injected`)
	if err != nil {
		t.Fatal(err)
	}
	if command != `example --name='a b; touch /tmp/injected'` {
		t.Fatalf("command = %q", command)
	}
}

func TestConfirmationPolicy(t *testing.T) {
	cases := []struct {
		risk     string
		appetite int
		want     bool
	}{
		{model.RiskNone, 0, true}, {model.RiskNone, 1, false},
		{model.RiskReversible, 1, true}, {model.RiskReversible, 2, false},
		{model.RiskDanger, 2, true},
	}
	for _, tc := range cases {
		if got := RequiresConfirmation(tc.risk, tc.appetite); got != tc.want {
			t.Errorf("(%q,%d) = %t", tc.risk, tc.appetite, got)
		}
	}
}
