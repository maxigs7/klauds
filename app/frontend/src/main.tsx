import React from 'react'
import ReactDOM from 'react-dom/client'
import { MainApp } from './MainApp'
import { PanelApp } from './PanelApp'

const isMain = new URLSearchParams(location.search).get('view') === 'main'

ReactDOM.createRoot(document.getElementById('root') as HTMLElement).render(
  <React.StrictMode>{isMain ? <MainApp /> : <PanelApp />}</React.StrictMode>,
)
