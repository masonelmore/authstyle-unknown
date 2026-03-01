# authstyle-unknown

Reproduction and documentation for a bug in Go's [`golang.org/x/oauth2`][oauth2] library where the `AuthStyleUnknown` probe swallows the real error when the first token request fails due to a configuration problem.

## Table of Contents

- [The Problem](#the-problem)
- [Background](#background)
- [Reproduction](#reproduction)
- [Potential Fixes](#potential-fixes)
- [Links](#links)

## The Problem

When `Endpoint.AuthStyle` is `AuthStyleUnknown` (the default), [`RetrieveToken`][retrieve-token] probes the token endpoint by trying two credential delivery methods:

1. Client credentials in the `Authorization` header (`AuthStyleInHeader`)
2. If that fails for any reason, retry with credentials in form params (`AuthStyleInParams`)

The second attempt overwrites the error from the first:

```go
token, err := doTokenRoundTrip(ctx, req)
if err != nil && needsAuthStyleProbe {
    // If we get an error, assume the server wants the
    // clientID & clientSecret in a different form.
    authStyle = AuthStyleInParams // the second way we'll try
    req, _ = newTokenRequest(tokenURL, clientID, clientSecret, v, authStyle)
    token, err = doTokenRoundTrip(ctx, req)
}
```

The probe works correctly when the provider rejects the wrong auth style without consuming the authorization code: the first attempt fails harmlessly, the second succeeds, and the style is cached for future requests.

The bug surfaces when:

1. The provider accepts header auth (the first method the probe tries)
2. The request fails for a reason unrelated to auth style (misconfiguration, expired key, invalid grant, etc.)
3. The provider consumes the authorization code during the failed request
4. The probe retries with params auth, which also fails
5. Only the second error is returned; the first error is silently discarded

The caller sees a misleading error (e.g., "code already redeemed") instead of the actual problem (e.g., "missing signing key").

## Background

This was discovered while configuring SSO for [Portainer][portainer-oauth] with Microsoft Entra ID.
The token request failed due to a missing signing key in the app registration (AADSTS50146), but the only error surfaced in Portainer's logs was that the authorization code had already been redeemed (AADSTS54005).

The Portainer team shipped an `AuthStyle` [configuration option][portainer-pr] as a workaround, allowing users to skip the probe entirely.

A [request to set `AuthStyle` explicitly][issue-535] on the library's Azure endpoint was closed as not planned, since Entra ID supports both header and params auth per [RFC 6749](https://datatracker.ietf.org/doc/html/rfc6749#section-2.3.1).
That's correct for style detection, but it doesn't address the error swallowing when the correctly-styled request fails for other reasons.

See [journal.md](journal.md) for a first-person account of debugging this.

## Reproduction

A mock token endpoint and `oauth2.Exchange()` call that demonstrates the bug.

```bash
go run .
```

Output:

```text
-> Request 1: credentials in Authorization header
-> Request 2: credentials in form params (probe fallback)
Exchange error: oauth2: "invalid_grant" "Authorization code has already been redeemed"
```

The mock returns "signing key not configured" on the first request (header auth) and "code already redeemed" on the second (params fallback).
Only the second error reaches the caller.

## Potential Fixes

Approaches for `RetrieveToken` when both probe attempts fail:

### 1. Join both errors

Use `errors.Join` so the caller sees both.
The function is in an `internal` package, so the error format isn't part of the public API.
This is what [#786][issue-786] suggests.

```diff
 token, err := doTokenRoundTrip(ctx, req)
 if err != nil && needsAuthStyleProbe {
+    headerErr := err
     authStyle = AuthStyleInParams
     req, _ = newTokenRequest(tokenURL, clientID, clientSecret, v, authStyle)
     token, err = doTokenRoundTrip(ctx, req)
+    if err != nil {
+        return nil, errors.Join(headerErr, err)
+    }
 }
```

### 2. Wrap the first error with fallback context

Return both errors wrapped with context about the probe sequence.
Both use `%w` (supported since Go 1.20), so `errors.Is`/`errors.As` can reach either error's chain.

```diff
 token, err := doTokenRoundTrip(ctx, req)
 if err != nil && needsAuthStyleProbe {
+    headerErr := err
     authStyle = AuthStyleInParams
     req, _ = newTokenRequest(tokenURL, clientID, clientSecret, v, authStyle)
     token, err = doTokenRoundTrip(ctx, req)
+    if err != nil {
+        return nil, fmt.Errorf("auth style probe failed: header: %w; params: %w", headerErr, err)
+    }
 }
```

### Downstream impact

Both approaches change the error that flows through `oauth2.Exchange()` to callers.
`RetrieveToken` is in an `internal` package, so the error format isn't a public API contract, but callers may rely on it in practice.

- **`err.Error()` string**: Changes with both approaches.
- **`errors.As(err, &oauth2.RetrieveError{})`**: Currently unwraps to the second error's `RetrieveError`. With either fix, it unwraps to the first (real) error instead. This is the point, but it's a behavior change for anyone keying on the fallback response.
- **Approach 2**: Both errors are wrapped with `%w` (multiple `%w` supported since Go 1.20; the library requires Go 1.25), so `errors.Is`/`errors.As` can reach either error's chain.

### 3. Remove auto-detection entirely

Require callers to set `AuthStyle` explicitly.
This would be a breaking change, but [#718][issue-718] and [#535][issue-535] show other problems caused by the probe.

## Links

**Upstream:**
- [golang/oauth2#786][issue-786]: Swallowed exception for header attempt if auth style is unknown
- [golang/oauth2#718][issue-718]: Auth style detection breaks on token refresh
- [golang/oauth2#535][issue-535]: Request to set AuthStyle on Azure endpoint (closed, not planned)
- [`RetrieveToken` source][retrieve-token]

**Portainer:**
- [portainer/portainer discussions#9924][portainer-discussion]: Original report of misleading error
- [portainer/portainer#11610][portainer-pr]: PR adding AuthStyle config option as workaround
- [Portainer's oauth2 usage][portainer-oauth]: `api/oauth/oauth.go`

[oauth2]: https://pkg.go.dev/golang.org/x/oauth2
[retrieve-token]: https://github.com/golang/oauth2/blob/v0.35.0/internal/token.go#L215
[issue-786]: https://github.com/golang/oauth2/issues/786
[issue-718]: https://github.com/golang/oauth2/issues/718
[issue-535]: https://github.com/golang/oauth2/issues/535
[portainer-discussion]: https://github.com/orgs/portainer/discussions/9924
[portainer-pr]: https://github.com/portainer/portainer/pull/11610
[portainer-oauth]: https://github.com/portainer/portainer/blob/2.39.0/api/oauth/oauth.go
