# hostinger-tui

Minimal Golang TUI (Bubble Tea) to manage Hostinger **VPS** VMs:

- List VMs
- Start / Stop / Restart
- SSH into selected VM (runs local `ssh`)

## Config location

Default: `~/.config/hostinger-tui/config.json`  
(Respects `XDG_CONFIG_HOME`)

Example:

```json
{
  "api": {
    "token": "YOUR_TOKEN",
    "base_url": "https://api.hostinger.com"
  },
  "ssh": {
    "user": "root"
  }
}
