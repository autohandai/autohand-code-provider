// Command terraform-provider-autohand serves the Autohand Terraform provider.
package main

import (
	"context"
	"log"

	"github.com/autohandai/autohand-code-provider/internal/provider"
	"github.com/hashicorp/terraform-plugin-framework/providerserver"
)

var version = "dev"

func main() {
	err := providerserver.Serve(context.Background(), provider.New(version), providerserver.ServeOpts{
		Address: "registry.terraform.io/autohandai/autohand",
	})
	if err != nil {
		log.Fatal(err)
	}
}
