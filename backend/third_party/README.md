# Added email dependency notices

`github.com/emersion/go-sasl` is pinned to
`v0.0.0-20241020182733-b788ff22d5a6` in `go.mod`.
It has an MIT license and no external module dependencies.
The complete upstream license is preserved in `go-sasl.LICENSE` and copied
into `/app/licenses` in both container targets.

Source: https://github.com/emersion/go-sasl/tree/b788ff22d5a6
License: https://github.com/emersion/go-sasl/blob/b788ff22d5a6/LICENSE

This is a community SASL implementation, not a Microsoft SDK or endorsement.
Azure behavior follows Microsoft's documented ACS SMTP configuration.
The cloud email service itself is billed by its provider; the dependency has
no license/subscription fee.
