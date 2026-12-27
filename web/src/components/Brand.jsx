import { Link } from 'react-router-dom'
import { useTheme } from '../theme/ThemeContext'
import { useLanguage } from '../i18n/LanguageContext'

export default function Brand({ app, compact = false, onHome }) {
  const { theme } = useTheme()
  const { t } = useLanguage()
  const customLogo = Boolean(app?.logoUrl)
  const defaultLogo = theme === 'dark'
    ? '/brand/goose-canvas-mark-white-transparent.png?v=1'
    : '/brand/goose-canvas-mark-black-transparent-v2.png?v=1'
  const logoUrl = app?.logoUrl || defaultLogo

  function handleClick(event) {
    if (!onHome || event.button !== 0 || event.metaKey || event.ctrlKey || event.shiftKey || event.altKey) return
    event.preventDefault()
    onHome()
  }

  return <Link to="/" className={`brand ${compact ? 'compact' : ''}`} onClick={handleClick}
    aria-label={`${app?.name || 'Goose Canvas'} · ${t('backHome')}`}>
    <img
      className={customLogo ? 'custom-logo' : 'default-logo'}
      src={logoUrl}
      alt={`${app?.name || 'Goose Canvas'} logo`}
    />
    <div><strong>{app?.name || 'Goose Canvas'}</strong>{!compact && <span>{t('brandTagline')}</span>}</div>
  </Link>
}
