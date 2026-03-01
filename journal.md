# Journal

A timeline of events as I recollect them today.

The original issue happened about three years ago (2023).
Some details might be a bit fuzzy.

## The Start - Misleading Error Messages

This all started when I was working on configuring SSO for Portainer using Azure AD (now Entra ID).

I don't remember our specific Azure AD config, but I believe it was an App Registration.
Maybe with some other component attached.
That was probably the part that added it to "My Apps" and handled user/group assignment/enrollment.

No matter what configuration I tried, I could not fix this error:

```text
AADSTS54005: OAuth2 Authorization code was already redeemed, please retry with a new valid code or use an existing refresh token
```

It didn't make any sense to me.
How could the auth token have already been used?
This led me down a rabbit hole where I setup a client similar to how Portainer uses oauth2.
I fired off the request, and stepped through the debugger.
That's when I found this block of code:

```go
	token, err := doTokenRoundTrip(ctx, req)
	if err != nil && needsAuthStyleProbe {
		authStyle = AuthStyleInParams // the second way we'll try
		req, _ = newTokenRequest(tokenURL, clientID, clientSecret, v, authStyle)
		token, err = doTokenRoundTrip(ctx, req)
	}
```

Which revealed the real error in the first call to `doTokenRoundTrip()`.

```text
AADSTS50146: This application is required to be configured with an application-specific signing key. It is either not configured with one, or the key has expired or is not yet valid.
```

Eating my auth token, and entering the auth probe branch.
The second call to `doTokenRoundTrip()` overwrites the same `err` from the first call.
Wiping out the true error for the auth failure.

What should have been a quick troubleshooting session for my App Registration turned into a multi-hour diversion.
I still had fun, though.
It was a good learning experience.

This led to me opening an [issue][portainer-issue] on the Portainer repo to support setting the `AuthStyle`.
I also noticed a magic number in the oauth2 library that I fixed in a PR to give it a name: `AuthStyleUnknown`.
I remember seeing `needsAuthStyleProbe := authStyle == 0` and being mildly annoyed enough that I had to think about what 0 meant, that I made the PR to fix it.
Nothing worse than needing to use extra brain cycles on unimportant things when you're already deep into a complex problem.
But I'm being a bit dramatic.
(Those mini context switches do bog you down, though.)

I don't remember why I didn't open an issue about the error swallowing thing.
It would have been a good experience.

That's why I'm here today.
To tie up loose ends.

[portainer-issue]: https://github.com/orgs/portainer/discussions/9924
