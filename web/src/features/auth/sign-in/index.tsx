/*
Copyright (C) 2023-2026 QuantumNous

This program is free software: you can redistribute it and/or modify
it under the terms of the GNU Affero General Public License as
published by the Free Software Foundation, either version 3 of the
License, or (at your option) any later version.

This program is distributed in the hope that it will be useful,
but WITHOUT ANY WARRANTY; without even the implied warranty of
MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE. See the
GNU Affero General Public License for more details.

You should have received a copy of the GNU Affero General Public License
along with this program. If not, see <https://www.gnu.org/licenses/>.

For commercial licensing, please contact support@quantumnous.com
*/
import { Link, useSearch } from '@tanstack/react-router'
import { useEffect, useRef, useState } from 'react'
import { useTranslation } from 'react-i18next'

import { Spinner } from '@/components/ui/spinner'
import { useStatus } from '@/hooks/use-status'

import { AuthLayout } from '../auth-layout'
import { TermsFooter } from '../components/terms-footer'
import { useOAuthLogin } from '../hooks/use-oauth-login'
import { shouldRedirectCubeSignup } from '../lib/auth-redirect'
import { UserAuthForm } from './components/user-auth-form'

export function SignIn() {
  const { t } = useTranslation()
  const { redirect, via, reason } = useSearch({ from: '/(auth)/sign-in' })
  const { status, loading, error, isPlaceholderData } = useStatus()
  const { handleOIDCLogin } = useOAuthLogin(status, '/dashboard')
  const started = useRef(false)
  const [failed, setFailed] = useState(false)
  const limited = reason === 'session-limit'
  const issuer = status?.oidc_authorization_endpoint
  const sessions =
    limited &&
    status?.cube_managed_oidc &&
    issuer &&
    URL.canParse(issuer) &&
    new URL(issuer).protocol === 'https:'
      ? new URL('/cube-sessions/?me#web', issuer).href
      : null
  const portal = !limited && via === 'cube' && !error && !failed
  const ready = Boolean(
    portal &&
    !isPlaceholderData &&
    status?.oidc_enabled &&
    status.oidc_client_id &&
    status.oidc_authorization_endpoint &&
    !status.user_agreement_enabled &&
    !status.privacy_policy_enabled
  )

  useEffect(() => {
    if (!ready || started.current) return
    started.current = true
    void handleOIDCLogin().then((startedLogin) => {
      if (!startedLogin) setFailed(true)
    })
  }, [ready, handleOIDCLogin])

  useEffect(() => {
    // Clearing via while the identity provider is loading makes the router
    // reveal the local form. Only change the history entry as the page leaves.
    function onPageHide() {
      if (started.current && window.location.pathname === '/sign-in') {
        window.history.replaceState(window.history.state, '', '/sign-in')
      }
    }
    function onPageShow(event: PageTransitionEvent) {
      if (event.persisted && started.current) setFailed(true)
    }
    window.addEventListener('pageshow', onPageShow)
    window.addEventListener('pagehide', onPageHide)
    return () => {
      window.removeEventListener('pageshow', onPageShow)
      window.removeEventListener('pagehide', onPageHide)
    }
  }, [])

  if (portal && (loading || isPlaceholderData || ready)) {
    return (
      <AuthLayout>
        <p role='status' className='flex items-center justify-center gap-3'>
          <Spinner aria-hidden='true' className='motion-reduce:animate-none' />
          {t('Signing you in with {{provider}}', { provider: 'Cube ID' })}
        </p>
      </AuthLayout>
    )
  }

  return (
    <AuthLayout>
      <div className='w-full space-y-8'>
        <div className='space-y-2'>
          <h2 className='text-center text-2xl font-semibold tracking-tight sm:text-left'>
            {t('Sign in')}
          </h2>
          {status &&
            !isPlaceholderData &&
            !shouldRedirectCubeSignup(status) &&
            !status.self_use_mode_enabled &&
            status?.register_enabled !== false && (
              <p className='text-muted-foreground text-left text-sm sm:text-base'>
                {t("Don't have an account?")}{' '}
                <Link
                  to='/sign-up'
                  className='hover:text-primary font-medium underline underline-offset-4'
                >
                  {t('Sign up')}
                </Link>
                .
              </p>
            )}
        </div>

        {limited && (
          <div role='alert' className='bg-muted rounded-lg p-4 text-sm'>
            {t(
              'Session limit reached. Sign out of an unused session, then try again.'
            )}
            {sessions && (
              <a
                className='mt-2 block underline'
                href={sessions}
                target='_blank'
                rel='noopener noreferrer'
              >
                {t('Manage Cube ID service sessions')}
              </a>
            )}
          </div>
        )}
        <UserAuthForm redirectTo={redirect} />

        <TermsFooter
          variant='sign-in'
          status={status}
          className='text-center'
        />
      </div>
    </AuthLayout>
  )
}
