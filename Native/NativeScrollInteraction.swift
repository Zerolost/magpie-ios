enum NativeScrollInteraction {
  static let restoreViewport: String = "return typeof window.magpieIOSCanRestoreViewport === 'function' && window.magpieIOSCanRestoreViewport()"

  static let install: String = """
  (() => {
    if (!document.body?.matches('body.web.window') || window.magpieIOSCanRestoreViewport) return
    const style = document.createElement('style')
    style.textContent = `
      html:is(.nav-morph,.theme-fade)::view-transition { pointer-events: none; }
      body.web.window > .view-ends,
      body.web.window > footer.foot #status.status:not(.err,.warn,.lift):has(.status-act) { pointer-events: none; }
      body.web.window > .view-ends:is(.on,:focus-within) > button,
      body.web.window > footer.foot #status.status > .status-act { pointer-events: auto; }
      body.web.window > :is(#modal.out,.pop.leaving),
      body.web.window > :is(#modal.out,.pop.leaving) * { pointer-events: none !important; }
      body.web.window > main.view:not([hidden],[inert],.plugin-page)
        :is(.holds,.led-rank,.pm-chgl):not(input,textarea,select,iframe,
          :is(.pop,dialog,.msheet,[contenteditable],[aria-modal="true"],[role="menu"],[role="listbox"]),
          :is(.pop,dialog,.msheet,[contenteditable],[aria-modal="true"],[role="menu"],[role="listbox"]) *),
      body.web.window > #modal .editor.framed > .ebody
        :is(.mchips,.mnames,.icon-grid,.applist,.sync-items,.pm-chgl):not(.msheet *) {
        overscroll-behavior-y: auto;
      }
      body.web.window > :is(.pop,dialog.action-confirm),
      body.web.window > .pop :is(ul,#pickerRail),
      body.web.window > #modal :is(.dialog,.msheet > .mnames) { overscroll-behavior-y: contain; }
    `
    document.head.append(style)
    window.magpieIOSCanRestoreViewport = () => {
      const view = document.querySelector('body.web.window > main.view:not([hidden])')
      if (!view || view.matches('[inert],.plugin-page') || document.activeElement?.matches('iframe')) return false
      if (document.querySelector('body > #modal:not([hidden]),body > .pop:not([hidden],.leaving),dialog[open]')) return false
      const viewport = window.visualViewport
      if (viewport && (Math.abs(viewport.scale - 1) > 0.01 || viewport.height + 1 < innerHeight)) return false
      return getComputedStyle(document.body).overflowY === 'hidden' && ['auto','scroll'].includes(getComputedStyle(view).overflowY)
    }
    const page = document.getElementById('view-plugins')
    if (!page) return
    const mark = form => {
      const field = form.querySelector('input.pm-minput')
      if (!form.id) form.id = 'magpie-plugins-manual-form'
      if (!field) return
      if (!field.id) field.id = 'magpie-plugins-manual'
      if (!field.getAttribute('aria-label')) field.setAttribute('aria-label', 'npm package or GitHub repository')
    }
    const observeBody = body => {
      observer.observe(body, {childList:true})
      const form = body.querySelector(':scope > form.pm-manual')
      if (form) mark(form)
    }
    const observer = new MutationObserver(records => {
      for (const record of records) {
        for (const node of record.addedNodes) {
          if (node.matches?.('form.pm-manual')) mark(node)
          if (node.matches?.('.pm-body') && record.target === page) observeBody(node)
        }
      }
    })
    observeBody(page)
    const body = page.querySelector(':scope > .pm-body')
    if (body) observeBody(body)
  })()
  """
}
