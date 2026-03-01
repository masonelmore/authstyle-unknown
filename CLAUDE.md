# CLAUDE.md

This file provides guidance to Claude Code (claude.ai/code) when working with code in this repository.

## Project Purpose

Reproduction environment and documentation for a bug in Go's `golang.org/x/oauth2` library.
When `AuthStyle` is `AuthStyleUnknown` (the default), the two-pass auth style probe swallows the error from the first request and only surfaces the (often misleading) error from the second attempt.

This was discovered through a Portainer + Azure AD (Microsoft Entra ID) SSO integration where the real error (missing signing key) was hidden, and users only saw a red herring about an already-redeemed auth code.

## Tech Stack

- Go 1.26.x
- Module path: `github.com/masonelmore/authstyle-unknown`
- Only dependency beyond stdlib: `golang.org/x/oauth2`

## Project Hosting

This project is on GitHub (not GitLab). Use `gh` CLI, not `glab`.

## Conventions

- When linking to source code on GitHub, use a release tag or commit SHA, not `master` or `develop`.
- When explaining edge cases or bugs, lead with a numbered step-by-step sequence. Prose supports the sequence, not the other way around.
- When proposing code changes to upstream projects, match their existing code style (e.g., single-return vs early-return, error handling patterns).
