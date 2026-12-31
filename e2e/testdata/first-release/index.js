// A stand-in for the application of the first release. Like the original,
// it is one page that keeps its place in the fragment and registers the
// service worker next to it.
window.firstRelease = true;
navigator.serviceWorker.register('/sw.js');
