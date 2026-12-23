import { Link } from 'react-router-dom'
import { useAppLogo } from '../../hooks/useAppLogo'
import { useAppName } from '../../hooks/useAppName'
import { UserMenu } from '../auth/UserMenu'
import { LanguageSelector } from './LanguageSelector'

export function PageHeader() {
  const appName = useAppName()
  const appLogo = useAppLogo()

  return (
    <header className="page-header">
      <Link to="/" className="page-header__brand">
        <img src={appLogo} alt="" className="lobby-layout__logo-img" />
        <span>{appName.trim() || 'Croquing'}</span>
      </Link>
      <div className="page-header__actions">
        <UserMenu />
        <LanguageSelector />
      </div>
    </header>
  )
}
