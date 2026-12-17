import React from 'react'
import ReactDOM from 'react-dom/client'
import { MainApp } from './MainApp'
import { PanelApp } from './PanelApp'
import { viewOf } from './views'

// The main window loads ?view=<its first view>; the panel has none.
const view = new URLSearchParams(location.search).get('view')

ReactDOM.createRoot(document.getElementById('root') as HTMLElement).render(
  <React.StrictMode>{view ? <MainApp initial={viewOf(view)} /> : <PanelApp />}</React.StrictMode>,
)
