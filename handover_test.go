package main

import (
	"os"
	"reflect"
	"testing"
)

func TestTakeHandover(t *testing.T) {
	t.Setenv(handoverEnv, `{"width":900,"height":600,"maximised":true,"warned":["/mouse"]}`)
	want := &handover{Width: 900, Height: 600, Maximised: true, Warned: []string{"/mouse"}}
	if got := takeHandover(); !reflect.DeepEqual(got, want) {
		t.Errorf("takeHandover() = %+v, want %+v", got, want)
	}
	if _, ok := os.LookupEnv(handoverEnv); ok {
		t.Error("the handover is still in the environment")
	}
	if got := takeHandover(); got != nil {
		t.Errorf("takeHandover() without a handover = %+v, want nil", got)
	}
}

func TestTakeDamagedHandover(t *testing.T) {
	t.Setenv(handoverEnv, "{")
	if got := takeHandover(); !reflect.DeepEqual(got, &handover{}) {
		t.Errorf("takeHandover() = %+v, want an empty handover", got)
	}
}

func TestHandoverEnviron(t *testing.T) {
	env := []string{"HOME=/home/user", "XDG_ACTIVATION_TOKEN=a", "DESKTOP_STARTUP_ID=b", handoverEnv + "={}", "LANG=id_ID.UTF-8"}
	want := []string{"HOME=/home/user", "LANG=id_ID.UTF-8"}
	if got := handoverEnviron(env); !reflect.DeepEqual(got, want) {
		t.Errorf("handoverEnviron() = %q, want %q", got, want)
	}
	if env[1] != "XDG_ACTIVATION_TOKEN=a" {
		t.Error("handoverEnviron changed its argument")
	}
}
