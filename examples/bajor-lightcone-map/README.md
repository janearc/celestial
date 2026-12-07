# Bajor and Idiran pointing map

From the Celestial checkout, generate the map and open it in a browser.

```sh
game lane tests -- go run ./examples/bajor-lightcone-map > /tmp/bajor-lightcone-map.html
```

The names and pointing setup come from Slayer's Bajor world, `cmd/bajor`.
The example uses synthetic circular orbits and `lightcone.Retarded` to
find both direct light rays. The plane, axes and scene year are schematic.
Offsets are Julian years from the fictional reception epoch of 2369.

The table gives each receiver's position at reception and the other
instrument's position at emission. The overview shows both complete
orbits and both photon paths. The insets show the shorter orbital arcs.

Bajor orbits at 43,500 ly and 230 km/s, and Idiran at 47,000 ly and
220 km/s. They start 90,000 ly apart. Both telescopes are assumed to
exist at the corresponding emission times.
