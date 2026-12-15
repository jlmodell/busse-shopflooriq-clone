# Govee andon inventory (from Jeff, 2026-12-15)

No secrets here. The API key lives only in `server/.env` (`GOVEE_API_KEY`).

| Name | Model | Device ID |
|---|---|---|
| RECEIVING | H6076 | DF:FB:D0:39:32:35:56:3B |
| Jonathan_Desk | H6052 | B8:F9:D8:32:37:36:75:4C |
| Jeisse_Office | H6052 | A6:0E:C9:32:37:36:78:59 |
| Decorrugation | H6052 | D3:0E:D8:32:37:36:6B:6F |
| QC_Packaging | H6052 | 4A:7B:D8:32:37:36:55:87 |
| Label_Room | H6052 | BE:44:D8:32:37:36:6C:3B |
| Label_Mezzanine | H6052 | 49:DE:D4:32:37:36:13:28 |
| Parts_Prep | H6052 | 55:24:D8:32:37:36:75:42 |
| Pack_Off | H6052 | EB:4D:D8:32:37:36:55:3E |
| Maintenance_William | H6008 | 77:B4:5C:E7:53:93:91:A6 |

10 devices here vs 11 andons in Shop Floor IQ — reconcile with the export (task 0.2).

## Open items
- Existing integration uses the **legacy** v1 endpoint `https://developer-api.govee.com/v1/devices/`. Govee's newer API is `https://openapi.api.govee.com/router/api/v1/`. Pick one after checking current docs; the client should hide which.
- LAN API support for H6052 / H6076 / H6008 is **unverified** — check Govee's LAN-supported model list and whether "LAN Control" appears in the Govee app for each.
- Existing setup also posts to a Discord webhook — find out what that does today (notifications?) before shutdown.
