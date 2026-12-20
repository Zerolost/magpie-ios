  async function refresh(snapshot, background = false) {
    const revision = ++installedRevision
    backAt = performance.now()
    window.dispatchEvent(new Event('magpie-plugin-change'))
    window.loadPluginPages?.()
    window.agentsStale?.()
    try {
      const result = Array.isArray(snapshot?.plugins) ? snapshot : await api('plugins')
      if (revision !== installedRevision) return
      applyInstalled(result)
    } catch (e) {
      if (revision === installedRevision) {
        failed = e.message
        draw()
        statusErr(e)
      }
      return
    }
    draw()
    window.renderPluginDot?.()
    askNPM(true)
    askGit(true)
    awaitNamed()
    const updateProviders = async () => {
      try {
        const next = await api('providers')
        if (revision !== installedRevision) return
        providers = next
        if (view === 'providers') renderProviders()
        if (view === 'plugins' && !midway()) draw()
      } catch (e) {
        if (revision === installedRevision && view === 'providers') statusErr(e)
      }
    }
    if (background) void updateProviders()
    else await updateProviders()
  }
