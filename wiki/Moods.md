# Moods

A mood is a look, a picture and a sound. They're the same moods as in the [Thistle browser](https://github.com/Edx-X11/Thistle/wiki/Moods): the same RBIScript, the same page and the same gallery, so one you made there works here.

Open **Moods**, pick one and press **Use here**. Where the browser has a mood for each workspace, Thistle Mail has one for **each account**. Switch account and the mood changes with it. "All inboxes" has its own too.

```rbis
// @name Rainy evening
mood.colors(bar: "#101527", tab: "#1c2340", text: "#dfe7fb", accent: "#ff7ac0")
mood.picture(:city, light: "#ffb35c")
mood.effect(:rain, 0.5)
mood.sound(:rain, 0.25)
```

The picture shows behind the app, most clearly when no message is open. Text colours are adjusted if they would be hard to read. A script can switch moods with `mood.use("Rainy evening")`.

`mood.weather("Glasgow")` asks [Open-Meteo](https://open-meteo.com/) for the weather there. Moods without it ask nothing.
