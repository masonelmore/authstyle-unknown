# Entra ID Live Test

Proves that Entra ID consumes the authorization code during the first token request.
When `AuthStyleUnknown` probes header auth and it fails, the fallback to form params
only sees "code already redeemed" instead of the real error.

## Prerequisites

- An Azure account ([Entra ID Free tier][entra-free] is sufficient)
- [Azure CLI][az-cli] (`az`), logged in with permissions to create app registrations and claims mapping policies
- [OpenTofu][tofu] or Terraform
- Go 1.25+

[entra-free]: https://www.microsoft.com/en-us/security/business/microsoft-entra-pricing
[az-cli]: https://learn.microsoft.com/en-us/cli/azure/install-azure-cli
[tofu]: https://opentofu.org/docs/intro/install/

## Setup

The Tofu config creates an Azure AD app registration with a claims mapping policy assigned to its service principal.
Claims mapping [requires a custom signing key][signing-key] on the app.
Since we don't configure one, token exchange fails with AADSTS50146.

```bash
tofu init
tofu apply
```

Source the generated env file:

```bash
source .env
```

## Run

```bash
go run .
```

1. Open the printed URL in your browser
2. Sign in with your Azure AD account
3. The callback captures the authorization code and exchanges it for a token

To see the real error (bypassing the probe), use `-header-auth`:

```bash
go run . -header-auth
```

## Expected output

Default mode (AuthStyleUnknown):

```
Exchange error: oauth2: "invalid_grant" "AADSTS54005: ..."

---
Got:      AADSTS54005 (authorization code already redeemed)
Expected: the real configuration error (hidden by the probe)
```

With `-header-auth` (single request, no probe):

```
Exchange error: oauth2: "invalid_request" "AADSTS50146: ..."

---
Got: AADSTS50146 (this is the real error from Entra ID)
```

The real error (AADSTS50146) was returned to the first probe request (header auth),
which consumed the authorization code.
The second probe request (form params) got AADSTS54005 because the code was already used.
Only the second error is returned to the caller.

## Teardown

```bash
tofu destroy
```

Deletes the app registration, claims mapping policy, and generated `.env` file.

[signing-key]: https://learn.microsoft.com/en-us/entra/identity-platform/jwt-claims-customization#security-considerations
