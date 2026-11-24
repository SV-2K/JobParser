// Open turns green on click so the clicked row stands out on return; a
// reload clears it. auxclick covers middle-click.
function markOpened(e) {
  var open = e.target.closest('.js-open');
  if (open && (e.type === 'click' || e.button === 1)) { open.classList.add('opened'); }
}
document.addEventListener('click', markOpened);
document.addEventListener('auxclick', markOpened);

// Row click toggles the detail row; Applied reveals the inline form.
document.addEventListener('click', function (e) {
  var t = e.target;
  var btn = t.closest('.js-applied');
  if (btn) {
    var form = btn.parentElement.querySelector('.applied-form');
    form.hidden = !form.hidden;
    if (!form.hidden) { form.querySelector('.amount').focus(); }
    return;
  }
  if (t.closest('a, button, input, select, form')) { return; }
  var row = t.closest('tr.jp-row');
  if (row && row.nextElementSibling) {
    row.nextElementSibling.hidden = !row.nextElementSibling.hidden;
  }
});
