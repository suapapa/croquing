import { Navigate, Route, Routes } from 'react-router-dom'
import { AppFooter } from './components/layout/AppFooter'
import { AuthProvider } from './contexts/AuthContext'
import { AdminUsersPage } from './pages/AdminUsersPage'
import { HomePage } from './pages/HomePage'
import { LobbyPage } from './pages/LobbyPage'
import { MyDrawingsPage } from './pages/MyDrawingsPage'
import { ProfilePage } from './pages/ProfilePage'
import { SessionGalleryPage } from './pages/SessionGalleryPage'
import { useLanguage } from './lib/i18n'
import './index.css'

function App() {
  useLanguage() // React to global language changes to trigger re-render

  return (
    <AuthProvider>
      <div className="app-shell">
        <div className="app-shell__main">
          <Routes>
            <Route path="/" element={<HomePage />} />
            <Route path="/lobby/:id" element={<LobbyPage />} />
            <Route path="/lobby/:id/gallery" element={<SessionGalleryPage />} />
            <Route path="/profile" element={<ProfilePage />} />
            <Route path="/me/drawings" element={<MyDrawingsPage />} />
            <Route path="/admin/users" element={<AdminUsersPage />} />
            <Route path="*" element={<Navigate to="/" replace />} />
          </Routes>
        </div>
        <AppFooter />
      </div>
    </AuthProvider>
  )
}

export default App
