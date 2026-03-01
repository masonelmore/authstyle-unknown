terraform {
  required_providers {
    azuread = {
      source  = "hashicorp/azuread"
      version = "~> 3.0"
    }
  }
}

provider "azuread" {}

data "azuread_client_config" "current" {}

resource "azuread_application" "test" {
  display_name     = "authstyle-unknown-test"
  sign_in_audience = "AzureADMyOrg"

  web {
    redirect_uris = ["http://localhost:8080/callback"]
  }
}

resource "azuread_service_principal" "test" {
  client_id = azuread_application.test.client_id
}

resource "azuread_claims_mapping_policy" "test" {
  display_name = "authstyle-unknown-test-policy"
  definition = [jsonencode({
    ClaimsMappingPolicy = {
      Version             = 1
      IncludeBasicClaimSet = true
      ClaimsSchema = [{
        Source       = "user"
        ID           = "employeeid"
        JwtClaimType = "employee_id"
      }]
    }
  })]
}

resource "azuread_service_principal_claims_mapping_policy_assignment" "test" {
  service_principal_id   = azuread_service_principal.test.id
  claims_mapping_policy_id = azuread_claims_mapping_policy.test.id
}

resource "azuread_application_password" "test" {
  application_id = azuread_application.test.id
  display_name   = "test-secret"
}

resource "local_sensitive_file" "env" {
  filename        = "${path.module}/.env"
  file_permission = "0600"
  content = <<-EOF
	export ENTRA_TENANT_ID='${data.azuread_client_config.current.tenant_id}'
	export ENTRA_CLIENT_ID='${azuread_application.test.client_id}'
	export ENTRA_CLIENT_SECRET='${azuread_application_password.test.value}'
	EOF
}
