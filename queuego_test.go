package queuego_test

import (
	"testing"

	"github.com/khalidmaquilang/queue-go"
)

func TestThePackageRegisters(t *testing.T) {
	client := newApp(t)

	if queuego.From(client.Context()) == nil {
		t.Fatal("From returned nil")
	}
}
