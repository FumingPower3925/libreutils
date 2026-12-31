// The first release of LibreUtils was a single page that kept its place in
// the fragment: /#/tools/<slug>, /#/about, /#/legal and /#/?category=<id>.
// Links and bookmarks of that form still arrive at the home page; this sends
// them on to the page they mean. It is loaded on the home page only, as a
// plain blocking script, so that the home page is not shown first.
(function () {
  var route = location.hash.slice(1);
  if (route.charAt(0) !== '/') return;
  var at = route.indexOf('?');
  var path = (at < 0 ? route : route.slice(0, at)).replace(/\/+$/, '');
  var tools = (document.currentScript.dataset.tools || '').split(' ');
  var target = null;

  var tool = /^\/tools\/([a-z0-9-]+)$/.exec(path);
  if (tool && tools.indexOf(tool[1]) !== -1) {
    target = '/tools/' + tool[1] + '/';
  } else if (path === '/about' || path === '/legal') {
    target = path + '/';
  } else if (path === '') {
    var category = at < 0 ? null : new URLSearchParams(route.slice(at + 1)).get('category');
    if (category && /^[a-z]+$/.test(category)) target = '/?category=' + category;
  }
  if (target) location.replace(target);
})();
