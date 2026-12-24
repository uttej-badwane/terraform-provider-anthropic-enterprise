package provider

import (
	"fmt"

	"github.com/hashicorp/terraform-plugin-testing/helper/resource"
	"github.com/hashicorp/terraform-plugin-testing/terraform"
)

// compositeImportID builds a parent/child import id from two attributes of
// a resource in state.
func compositeImportID(addr, parentAttr, childAttr string) resource.ImportStateIdFunc {
	return func(s *terraform.State) (string, error) {
		rs, ok := s.RootModule().Resources[addr]
		if !ok {
			return "", fmt.Errorf("%s not in state", addr)
		}
		return rs.Primary.Attributes[parentAttr] + "/" + rs.Primary.Attributes[childAttr], nil
	}
}
