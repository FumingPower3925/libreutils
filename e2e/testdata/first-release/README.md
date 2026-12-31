# The first release, as a browser remembers it

These files stand for LibreUtils 0.2.0, the single-page release that is
published at the time of the rewrite. The end-to-end tests serve them first,
let a browser install them, and then publish the new site in their place: the
upgrade every returning visitor goes through.

- `sw.js`, `manifest.json` and `favicon.svg` are the files of that release,
  unchanged. The service worker is the part that matters: it keeps its files
  in a cache named `libreutils-v0.2.0` and answers from it before asking the
  network.
- `index.html`, `index.js` and `styles.css` are small stand-ins for the
  application, with the same names. Like the original, the page keeps its
  place in the fragment (`/#/tools/<slug>`) and registers `/sw.js`.
