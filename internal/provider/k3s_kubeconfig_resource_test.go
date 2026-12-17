package provider

import (
	"context"
	"fmt"
	"testing"
	"time"

	frameworkresource "github.com/hashicorp/terraform-plugin-framework/resource"
	resourceschema "github.com/hashicorp/terraform-plugin-framework/resource/schema"
	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/plancheck"
)

func TestK3sKubeConfigResourceMetadata(t *testing.T) {
	r := NewK3sKubeConfigResource()
	resp := &frameworkresource.MetadataResponse{}

	r.Metadata(context.Background(), frameworkresource.MetadataRequest{ProviderTypeName: "k3s"}, resp)

	if got, want := resp.TypeName, "k3s_kubeconfig"; got != want {
		t.Errorf("TypeName = %q, want %q", got, want)
	}
}

func TestK3sKubeConfigResourceAuthHostDoesNotRequireReplace(t *testing.T) {
	authSchema, ok := kubeConfigResourceSSHSchema().(resourceschema.SingleNestedAttribute)
	if !ok {
		t.Fatalf("kubeConfigResourceSSHSchema() = %T, want resourceschema.SingleNestedAttribute", kubeConfigResourceSSHSchema())
	}

	hostSchema, ok := authSchema.Attributes["host"].(resourceschema.StringAttribute)
	if !ok {
		t.Fatalf("auth.host schema = %T, want resourceschema.StringAttribute", authSchema.Attributes["host"])
	}

	if got := len(hostSchema.PlanModifiers); got != 0 {
		t.Fatalf("auth.host has %d plan modifiers, want 0", got)
	}
}

func TestAccK3sKubeConfigResourceReplaceWhenMissing(t *testing.T) {
	skipUnlessAcc(t)

	prefix := fmt.Sprintf("kubeconfig-%d", time.Now().UnixNano())
	serverNames := []string{prefix + "-server"}
	h, err := NewDockerComposeTestHarness(t, serverNames)
	if err != nil {
		t.Fatalf("Failed to create test harness: %s", err)
	}
	defer h.Teardown()

	if err := h.Setup(); err != nil {
		t.Fatalf("Failed to set up test environment: %s", err)
	}

	server, err := h.GetServer(serverNames[0])
	if err != nil {
		t.Fatal(err)
	}
	envBlock := k3sAcceptanceEnvBlock()

	k3sKubeConfig := fmt.Sprintf(`
provider "k3s" {}

resource k3s_server "main" {
	auth = {
		user     = "root"
		host     = "localhost"
		password = "rootpassword"
		port     = %d
	}
%s

	config = <<-YAML
	disable-agent: true
	disable:
	  - traefik
	  - servicelb
	  - metrics-server
	snapshotter: native
	write-kubeconfig-mode: "0600"
	tls-san:
	  - localhost
	YAML
}

resource k3s_kubeconfig "main" {
	auth = {
		user     = "root"
		host     = "localhost"
		password = "rootpassword"
		port     = %d
	}

	hostname = "localhost"

	depends_on = [k3s_server.main]
}
`, server.Port, envBlock, server.Port)

	resource.Test(t, resource.TestCase{
		ProtoV6ProviderFactories: testAccProtoV6ProviderFactories,
		Steps: []resource.TestStep{
			{
				Config: k3sKubeConfig,
				Check: resource.ComposeAggregateTestCheckFunc(
					resource.TestCheckResourceAttrSet("k3s_kubeconfig.main", "id"),
					resource.TestCheckResourceAttrSet("k3s_kubeconfig.main", "kubeconfig"),
					resource.TestCheckResourceAttr("k3s_kubeconfig.main", "k3s_url", "https://localhost:6443"),
					resource.TestCheckResourceAttr("k3s_kubeconfig.main", "cluster_auth.server", "https://localhost:6443"),
					checkK3sServerInstalled(server),
				),
			},
			{
				PreConfig: func() {
					removeK3sFromServer(t, server, "k3s")
				},
				Config:             k3sKubeConfig,
				PlanOnly:           true,
				ExpectNonEmptyPlan: true,
				ConfigPlanChecks: resource.ConfigPlanChecks{
					PostApplyPostRefresh: []plancheck.PlanCheck{
						plancheck.ExpectResourceAction("k3s_server.main", plancheck.ResourceActionDestroyBeforeCreate),
						plancheck.ExpectResourceAction("k3s_kubeconfig.main", plancheck.ResourceActionDestroyBeforeCreate),
					},
				},
			},
		},
	})
}
