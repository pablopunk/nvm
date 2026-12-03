package actioncli

import (
	"context"
	"encoding/json"
	"maps"
	"strings"
	"testing"
	"time"
)

func TestParseRunArgumentsAcceptsBothFlagForms(t *testing.T) {
	got, err := parseRunArguments([]string{"--arg", "text=a=b c", "--arg=count=3", "--arg", "empty="})
	want := Arguments{"text": "a=b c", "count": "3", "empty": ""}
	if err != nil || !maps.Equal(got, want) {
		t.Fatalf("got %v %v, want %v", got, err, want)
	}
	if got, err := parseRunArguments(nil); err != nil || got != nil {
		t.Fatalf("no words: %v %v", got, err)
	}
}

func TestParseRunArgumentsRefusesMalformedWords(t *testing.T) {
	for _, words := range [][]string{{"extra"}, {"--arg"}, {"--arg", "novalue"}, {"--arg", "=x"}, {"--arg=a=1", "--arg", "a=2"}, {"-a", "x=1"}} {
		if _, err := parseRunArguments(words); err == nil {
			t.Errorf("%q was accepted", words)
		}
	}
}

func TestRequestWireShapeAndVersion(t *testing.T) {
	plain, _ := json.Marshal(newRequest("extension:x:y", nil))
	if string(plain) != `{"v":1,"action":"extension:x:y"}` {
		t.Fatalf("plain request changed shape: %s", plain)
	}
	withArgs, _ := json.Marshal(newRequest("extension:x:y", Arguments{"name": "Ada"}))
	if string(withArgs) != `{"v":2,"action":"extension:x:y","args":[{"name":"name","value":"Ada"}]}` {
		t.Fatalf("request with arguments: %s", withArgs)
	}
	var back Request
	if json.Unmarshal(withArgs, &back) != nil || !back.understood() || back.Arguments["name"] != "Ada" {
		t.Fatalf("round trip: %+v", back)
	}
}

func TestServerRefusesArgumentsItCannotTrust(t *testing.T) {
	called := false
	dispatch := func(context.Context, string, Arguments) Response { called = true; return Response{Outcome: Completed} }
	long := strings.Repeat("x", maxArgumentValueBytes+1)
	for _, raw := range []string{
		`{"v":1,"action":"x","args":[{"name":"a","value":"1"}]}`,
		`{"v":2,"action":"x","args":[{"name":"","value":"1"}]}`,
		`{"v":2,"action":"x","args":[{"name":"a b","value":"1"}]}`,
		`{"v":2,"action":"x","args":[{"name":"a=b","value":"1"}]}`,
		`{"v":2,"action":"x","args":[{"name":"a","value":"` + long + `"}]}`,
		`{"v":2,"action":"x","args":[{"name":"a","value":1}]}`,
		`{"v":2,"action":"x","args":[{"name":"a","value":"1"},{"name":"a","value":"2"}]}`,
		`{"v":2,"action":"x","args":[{"name":"a","value":null}]}`,
		`{"v":2,"action":"x","args":[{"name":null,"value":"1"}]}`,
		`{"v":2,"action":"x","args":[{"name":"a"}]}`,
		`{"v":2,"action":"x","args":{"a":"1"}}`,
		`{"v":2,"action":"x","args":[null]}`,
		`{"v":2,"action":"x","args":[]}`,
		`{"v":2,"action":"x"}`,
		`{"v":1,"action":"x","args":[]}`,
		`{"v":2,"action":"x","args":[{"name":"a","value":"1"}],"args":[{"name":"b","value":"2"}]}`,
		`{"v":2,"action":"x","action":"y","args":[{"name":"a","value":"1"}]}`,
		`{"v":2,"action":"x","args":[{"name":"a","name":"b","value":"1"}]}`,
		`{"v":2,"action":"x","args":[{"name":"a","value":"1","value":"2"}]}`,
	} {
		if r := answer(context.Background(), strings.NewReader(raw+"\n"), dispatch); r.Outcome != Rejected {
			t.Errorf("%.60s: %v", raw, r)
		}
	}
	if called {
		t.Fatal("a refused request reached the dispatcher")
	}
}

func TestArgumentPairsRoundTripInNameOrder(t *testing.T) {
	encoded, _ := json.Marshal(Arguments{"b": "2", "a": "1", "empty": ""})
	if string(encoded) != `[{"name":"a","value":"1"},{"name":"b","value":"2"},{"name":"empty","value":""}]` {
		t.Fatalf("pairs %s", encoded)
	}
	var back Arguments
	if err := json.Unmarshal(encoded, &back); err != nil || !maps.Equal(back, Arguments{"b": "2", "a": "1", "empty": ""}) {
		t.Fatalf("round trip %v %v", back, err)
	}
}

func TestRefuseRepeatedKeysReadsNestedObjectsAndArrays(t *testing.T) {
	for raw, repeated := range map[string]bool{
		`{"a":1,"b":{"a":2},"c":[{"a":1},{"a":2}]}`: false,
		`{"a":[1,{"x":1}],"b":"a","a":2}`:           true,
		`[{"k":"k","v":{"k":1}},{"k":1,"k":2}]`:     true,
		`{"a":{"b":[],"b":1}}`:                      true,
	} {
		if got := refuseRepeatedKeys([]byte(raw)) != nil; got != repeated {
			t.Errorf("%s: repeated=%v", raw, got)
		}
	}
}

func TestServerRefusesTooManyArguments(t *testing.T) {
	args := Arguments{}
	for i := range maxArguments + 1 {
		args[string(rune('a'+i))] = "1"
	}
	encoded, _ := json.Marshal(newRequest("x", args))
	r := answer(context.Background(), strings.NewReader(string(encoded)+"\n"), func(context.Context, string, Arguments) Response {
		return Response{Outcome: Completed}
	})
	if r.Outcome != Rejected {
		t.Fatalf("%d arguments were accepted", len(args))
	}
}

func TestArgumentsReachTheDispatcherUnchanged(t *testing.T) {
	var got Arguments
	deps, _, _, _ := newDeps(pipeServer(func(_ context.Context, _ string, args Arguments) Response {
		got = args
		return Response{Outcome: Started}
	}))
	if code := Main([]string{"run", "extension:x:y", "--arg", "name=Ada Lovelace", "--arg=n=2"}, deps); code != ExitOK {
		t.Fatalf("exit %d", code)
	}
	if !maps.Equal(got, Arguments{"name": "Ada Lovelace", "n": "2"}) {
		t.Fatalf("dispatcher got %v", got)
	}
}

func TestMalformedArgumentsAreAUsageErrorAndNeverDial(t *testing.T) {
	dialed := false
	deps, _, errOut, starts := newDeps(pipeServer(func(context.Context, string, Arguments) Response {
		dialed = true
		return Response{Outcome: Completed}
	}))
	for _, args := range [][]string{
		{"run", "x", "--arg", "bad"},
		{"run", "x", "--arg", "a=" + strings.Repeat("x", maxArgumentValueBytes+1)},
		{"run", "x", "--arg", "a=1", "--arg", "a=2"},
	} {
		if code := Main(args, deps); code != ExitUsage {
			t.Errorf("%.40q: exit %d", args, code)
		}
	}
	if dialed || *starts != 0 || errOut.Len() == 0 {
		t.Fatalf("dialed=%v starts=%d stderr=%q", dialed, *starts, errOut)
	}
}

func TestServerDecodesOnlyTheExactKeysOfThisVersion(t *testing.T) {
	called := false
	dispatch := func(context.Context, string, Arguments) Response { called = true; return Response{Outcome: Completed} }
	for _, raw := range []string{
		`{"v":2,"action":"x","ARGS":[{"name":"a","value":"1"}]}`,
		`{"v":2,"Action":"x","args":[{"name":"a","value":"1"}]}`,
		`{"v":1,"action":"x","extra":true}`,
		`{"action":"x"}`,
		`{"v":1}`,
		`{"v":2,"action":"x","args":[{"Name":"a","value":"1"}]}`,
		`{"v":2,"action":"x","args":[{"name":"a","value":"1","note":"x"}]}`,
		`{"v":2,"action":"x","args":[{"name":"a","\u0076alue":"1","value":"2"}]}`,
		"{\"v\":1,\"action\":\"x\xff\"}",
		"{\"v\":2,\"action\":\"x\",\"args\":[{\"name\":\"a\",\"value\":\"\xc3\"}]}",
	} {
		if r := answer(context.Background(), strings.NewReader(raw+"\n"), dispatch); r.Outcome != Rejected {
			t.Errorf("%q: %v", raw, r)
		}
	}
	if called {
		t.Fatal("a request with an unknown shape reached the dispatcher")
	}
	if r := answer(context.Background(), strings.NewReader(`{"v":2,"action":"x","args":[{"name":"a","value":"1"}]}`+"\n"), dispatch); r.Outcome != Completed {
		t.Fatalf("an exact request was refused: %v", r)
	}
}

func TestArgsPresenceFollowsTheVersion(t *testing.T) {
	dispatch := func(context.Context, string, Arguments) Response { return Response{Outcome: Completed} }
	for _, raw := range []string{
		`{"v":1,"action":"x","args":null}`,
		`{"v":1,"action":"x","args":[]}`,
		`{"v":2,"action":"x","args":null}`,
		`{"v":2,"action":"x","args":[]}`,
		`{"v":2,"action":"x","args":{}}`,
		`{"v":2,"action":"x"}`,
	} {
		if r := answer(context.Background(), strings.NewReader(raw+"\n"), dispatch); r.Outcome != Rejected {
			t.Errorf("%s: %v", raw, r)
		}
	}
	if r := answer(context.Background(), strings.NewReader(`{"v":1,"action":"x"}`+"\n"), dispatch); r.Outcome != Completed {
		t.Fatalf("a plain request was refused: %v", r)
	}
}

func TestOnlyRequestsWithArgumentsGetTheLongerDeadlines(t *testing.T) {
	if got := dispatchTimeoutOf(newRequest("x", nil)); got != 20*time.Second {
		t.Errorf("plain dispatch bound %s", got)
	}
	if got := answerTimeoutOf(nil); got != 25*time.Second {
		t.Errorf("plain answer bound %s, older clients wait 25s", got)
	}
	if got := dispatchTimeoutOf(newRequest("x", Arguments{"a": "1"})); got != ArgumentsDispatchTimeout {
		t.Errorf("arguments dispatch bound %s", got)
	}
	if answerTimeoutOf(Arguments{"a": "1"}) <= ArgumentsDispatchTimeout {
		t.Error("a client with arguments gives up before the server")
	}
	var deadline time.Duration
	answer(context.Background(), strings.NewReader(`{"v":1,"action":"x"}`+"\n"), func(ctx context.Context, _ string, _ Arguments) Response {
		at, _ := ctx.Deadline()
		deadline = time.Until(at)
		return Response{Outcome: Completed}
	})
	if deadline > DispatchTimeout {
		t.Errorf("a plain dispatch got %s", deadline)
	}
}
