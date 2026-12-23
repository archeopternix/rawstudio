# White Balance

The desktop estimates neutral midtones on the last applied preview. The temperature control ranges from 2500 K to 8500 K in 50 K steps. Tint ranges from −100 (green) to +100 (magenta).

| Preset | Temperature |
|---|---:|
| Daylight | 5500 K |
| Cloudy | 6500 K |
| Shade | 7500 K |
| Tungsten | 3200 K |
| Fluorescent | 4000 K |
| Flash | 6000 K |

Presets set tint to zero. Manual changes select Custom. A temperature of 5500 K and zero tint leave the image unchanged.

The `white_balance` adjustment stores the approximate RGB correction in `balance.kelvin` and `balance.tint`. Omitting `balance` retains legacy automatic processing. Camera RAW gains are separate.
