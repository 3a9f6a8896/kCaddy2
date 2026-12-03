package caddyconfig_test

import (
	"testing"

	"github.com/3a9f6a8896/kcaddy2/app/services/caddyconfig"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestValidateRootJail_underBase(t *testing.T) {
	doc := &caddyconfig.Document{
		Paths: &caddyconfig.PathsConfig{Root: "/data/kcaddy"},
	}
	var bag caddyconfig.IssueBag
	caddyconfig.ValidateRootJail(doc, "/data/kcaddy", &bag)
	assert.Empty(t, bag.Items())
}

func TestValidateRootJail_outsideBase(t *testing.T) {
	doc := &caddyconfig.Document{
		Paths: &caddyconfig.PathsConfig{Root: "/tmp/evil"},
	}
	var bag caddyconfig.IssueBag
	caddyconfig.ValidateRootJail(doc, "/data/kcaddy", &bag)
	require.Len(t, bag.Items(), 1)
	assert.Equal(t, "paths.root_jail", bag.Items()[0].Code)
}
