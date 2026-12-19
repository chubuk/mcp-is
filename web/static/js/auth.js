const Auth = {
    // Входной URL приложения (URL входа из карточки InSales) для повторного
    // автологина. Параметры — из localStorage (запоминаются при успешном входе).
    insalesEntryURL() {
        const shop = localStorage.getItem('insales_shop') || '';
        const insalesId = localStorage.getItem('insales_id') || '';
        if (!/^[a-z0-9.-]+(:\d+)?$/i.test(shop) || !/^[a-z0-9_-]+$/i.test(insalesId)) return '';
        return '/app?shop=' + encodeURIComponent(shop) + '&insales_id=' + encodeURIComponent(insalesId);
    },

    renderLogin() {
        return `
            <div class="auth-page">
                <div class="auth-card">
                    <h1>MCP IS</h1>
                    <p class="subtitle">Вход в панель управления</p>
                    <div id="alert"></div>
                    <form id="login-form">
                        <div class="form-group">
                            <label>Email, телефон или никнейм</label>
                            <input type="text" id="login" required autocomplete="username">
                        </div>
                        <div class="form-group">
                            <label>Пароль</label>
                            <input type="password" id="password" required autocomplete="current-password">
                        </div>
                        <button type="submit" class="btn btn--primary" style="width:100%">🔑 Войти</button>
                    </form>
                    <p class="link"><a href="/forgot-password">Забыли пароль?</a></p>
                    <p class="link">Нет аккаунта? <a href="/register">Зарегистрироваться</a></p>
                </div>
            </div>`;
    },

    renderRegister() {
        return `
            <div class="auth-page">
                <div class="auth-card">
                    <h1>Регистрация</h1>
                    <p class="subtitle">Создайте аккаунт для управления магазином</p>
                    <div id="alert"></div>
                    <form id="register-form">
                        <div class="form-group">
                            <label>Никнейм *</label>
                            <input type="text" id="reg-nickname" required>
                        </div>
                        <div class="form-group">
                            <label>Email</label>
                            <input type="email" id="reg-email">
                        </div>
                        <div class="form-group">
                            <label>Телефон</label>
                            <input type="tel" id="reg-phone">
                        </div>
                        <div class="form-group">
                            <label>Имя</label>
                            <input type="text" id="reg-firstname">
                        </div>
                        <div class="form-group">
                            <label>Фамилия</label>
                            <input type="text" id="reg-lastname">
                        </div>
                        <button type="submit" class="btn btn--primary" style="width:100%">➕ Зарегистрироваться</button>
                    </form>
                    <p class="link">Уже есть аккаунт? <a href="/login">Войти</a></p>
                </div>
            </div>`;
    },

    bindLogin() {
        const expired = new URLSearchParams(location.search).get('expired');
        const pending = new URLSearchParams(location.search).get('pending_install');
        if (expired) {
            const alert = document.getElementById('alert');
            // retry_at жив → авто-вход уже пробовали и он не вышел (критик: разные тексты).
            const autoTried = parseInt(sessionStorage.getItem('autologin_retry') || '0', 10) > 0;
            const head = autoTried
                ? '<strong>Не удалось войти автоматически.</strong> Войдите через InSales — пароль не понадобится.'
                : '<strong>Сессия истекла.</strong> Войдите заново — пароль не понадобится, если входить через InSales.';
            if (alert) {
                // eslint-disable-next-line no-unsanitized/property -- статические строки
                alert.innerHTML = `<div class="alert alert--info">${head}</div>`;
            }
        }
        // Повторный вход через InSales показываем всегда, когда путь известен:
        // пользователь мог бросить авто-вход на логине InSales и вернуться без токена.
        {
            const entry = Auth.insalesEntryURL();
            const shop = localStorage.getItem('insales_shop') || '';
            const admin = /^[a-z0-9.-]+(:\d+)?$/i.test(shop)
                ? `<p class="link"><a href="https://${esc(shop)}/admin2/applications" target="_blank" rel="noopener">📋 Список приложений в личном кабинете InSales</a></p>`
                : '';
            const retry = entry
                ? `<button class="btn btn--primary" id="expired-retry" style="width:100%">🔁 Войти через InSales</button>`
                : '';
            if (entry || admin) {
                const alert = document.getElementById('alert');
                if (alert) {
                    // eslint-disable-next-line no-unsanitized/method -- строки статические, shop экранирован esc()
                    alert.insertAdjacentHTML('beforeend', retry + admin);
                    const btn = document.getElementById('expired-retry');
                    if (btn) btn.addEventListener('click', () => { location.href = entry; });
                }
            }
        }
        if (pending) {
            const alert = document.getElementById('alert');
            if (alert) {
                alert.innerHTML = '<div class="alert alert--info">Магазин InSales ожидает привязки. Войдите в существующий аккаунт или подтвердите привязку кодом с почты.</div>';
                alert.insertAdjacentHTML('afterend', `
                    <div id="link-code-block">
                        <button class="btn btn--secondary" id="send-link-code" style="width:100%">📧 Отправить код на e-mail</button>
                        <div id="link-code-wrap"></div>
                    </div>`);
                document.getElementById('send-link-code').addEventListener('click', async () => {
                    const r = await API.post('/api/link-code/send', { insales_id: pending });
                    if (r && r.ok) {
                        const to = r.data.email ? ' на ' + r.data.email : '';
                        Auth.showSuccess('Код отправлен' + to + '.');
                        Auth.renderLinkCodeForm(pending);
                    } else {
                        Auth.showError(r ? r.data.error : 'Ошибка сервера');
                    }
                });
            }
        }
        document.getElementById('login-form').addEventListener('submit', async (e) => {
            e.preventDefault();
            const login = document.getElementById('login').value;
            const password = document.getElementById('password').value;

            const res = await API.post('/api/login', { login, password });
            if (res && res.ok) {
                API.clearSession();
                API.setToken(res.data.token);
                localStorage.setItem('nickname', res.data.nickname);
                localStorage.setItem('role', res.data.role);
                localStorage.setItem('user_id', res.data.user_id);

                const pending = new URLSearchParams(location.search).get('pending_install');
                if (pending) {
                    Auth.linkPendingInstall(pending);
                    return;
                }
                if (res.data.require_password_change) {
                    App.navigate('/force-change-password');
                } else {
                    App.goReturnTo();
                }
            } else if (res && res.status === 403 && res.data.require_email) {
                Auth.renderVerifyCodeForm(res.data.user_id);
            } else {
                Auth.showError(res ? res.data.error : 'Ошибка сервера');
            }
        });
    },

    // Форма ввода кода подтверждения e-mail + пароль (verify-before-use).
    renderVerifyCodeForm(userId) {
        Auth.showError('e-mail не подтверждён. Введите код из письма и задайте пароль.');
        const wrap = document.getElementById('alert');
        if (!wrap || document.getElementById('verify-code-form')) return;
        wrap.insertAdjacentHTML('beforeend', `
            <form id="verify-code-form">
                <div class="form-group">
                    <label>Код подтверждения</label>
                    <input type="text" id="verify-code" required inputmode="numeric" maxlength="6" autocomplete="one-time-code">
                </div>
                <div class="form-group">
                    <label>Пароль</label>
                    <input type="password" id="verify-password" required minlength="8" autocomplete="new-password">
                    <small style="color:var(--muted,#707070)">Минимум 8 символов, заглавная буква и цифра</small>
                </div>
                <button type="submit" class="btn btn--primary" style="width:100%">✅ Подтвердить и задать пароль</button>
            </form>
            <p class="link"><a href="#" id="resend-verify-code">Отправить код повторно</a></p>`);
        document.getElementById('verify-code-form').addEventListener('submit', async (e) => {
            e.preventDefault();
            const code = document.getElementById('verify-code').value.trim();
            const password = document.getElementById('verify-password').value;
            const r = await API.post('/api/verify-email', { user_id: userId, code, password });
            if (r && r.ok) {
                Auth.showSuccess('e-mail подтверждён и пароль задан! Теперь войдите.');
            } else {
                Auth.showError(r ? r.data.error : 'Ошибка сервера');
            }
        });
        document.getElementById('resend-verify-code').addEventListener('click', async (e) => {
            e.preventDefault();
            const r = await API.post('/api/verify-email/resend', { user_id: userId });
            if (r && r.ok) Auth.showSuccess('Код отправлен повторно.');
            else Auth.showError(r ? r.data.error : 'Слишком часто. Попробуйте позже.');
        });
    },

    // Форма кода привязки магазина InSales (pending_link).
    renderLinkCodeForm(insalesId) {
        const wrap = document.getElementById('link-code-wrap');
        if (!wrap || document.getElementById('link-code-form')) return;
        wrap.innerHTML = `
            <form id="link-code-form">
                <div class="form-group">
                    <label>Код из письма</label>
                    <input type="text" id="link-code" required inputmode="numeric" maxlength="6" autocomplete="one-time-code">
                </div>
                <button type="submit" class="btn btn--primary" style="width:100%">🔗 Привязать магазин</button>
            </form>`;
        document.getElementById('link-code-form').addEventListener('submit', async (e) => {
            e.preventDefault();
            const code = document.getElementById('link-code').value.trim();
            const r = await API.post('/api/link-code/verify', { insales_id: insalesId, code });
            if (r && r.ok && r.data.code) {
                // Код меняем на JWT сразу в JS — без попадания в URL/историю.
                const ex = await API.post('/api/exchange-code', { code: r.data.code });
                if (ex && ex.ok) {
                    API.clearSession();
                    API.setToken(ex.data.token);
                    localStorage.setItem('nickname', ex.data.nickname);
                    localStorage.setItem('role', ex.data.role);
                    localStorage.setItem('user_id', ex.data.user_id);
                    if (ex.data.api_key) {
                        localStorage.setItem('fresh_api_key', ex.data.api_key);
                        localStorage.setItem('fresh_connection_name', ex.data.connection_name || '');
                    }
                    App.navigate('/onboarding');
                } else {
                    Auth.showError('Не удалось обменять код. Откройте приложение из InSales ещё раз.');
                }
            } else {
                Auth.showError(r ? r.data.error : 'Ошибка сервера');
            }
        });
    },

    async linkPendingInstall(insalesId) {
        const res = await API.post('/api/shops/link-pending', { insales_id: insalesId });
        if (res && res.ok) {
            if (res.data.api_key) {
                localStorage.setItem('fresh_api_key', res.data.api_key);
                localStorage.setItem('fresh_connection_name', res.data.connection_name || '');
            }
            App.navigate('/onboarding');
        } else if (res && res.status === 403) {
            Auth.showError('Привязка недоступна: магазин уже привязан или ожидает подтверждения кодом с почты.');
        } else {
            Auth.showError(res && res.data && res.data.error ? res.data.error : 'Не удалось привязать магазин. Попробуйте войти заново.');
            App.navigate('/dashboard');
        }
    },

    renderOnboardConfig() {
        const sel = document.getElementById('onboard-client-type');
        const out = document.getElementById('onboard-config-output');
        if (!sel || !out) return;
        const type = (Auth._onboardTypes || []).find(t => t.id === sel.value);
        if (!type) {
            out.style.display = 'none';
            localStorage.removeItem('mcp_client_type');
            return;
        }
        localStorage.setItem('mcp_client_type', type.id);
        const config = AIKeys.fillTemplate(type.config_template, Auth._onboardAlias || 'mcp-is', Auth._onboardUrl, Auth._onboardKey);
        document.getElementById('onboard-config-code').textContent = config;
        document.getElementById('onboard-file-hint').textContent =
            type.file_description ? 'Файл: ' + (type.file_name || '—') + ' → ' + type.file_description : '';
        document.getElementById('onboard-download-btn').style.display = type.file_name ? 'inline-block' : 'none';
        out.style.display = 'block';
    },

    copyOnboardConfig() {
        const code = document.getElementById('onboard-config-code');
        if (!code) return;
        navigator.clipboard.writeText(code.textContent).then(() => {
            Auth.showSuccess('Конфигурация скопирована');
        }).catch(() => {});
    },

    downloadOnboardConfig() {
        const code = document.getElementById('onboard-config-code');
        const sel = document.getElementById('onboard-client-type');
        if (!code || !sel) return;
        const type = (Auth._onboardTypes || []).find(t => t.id === sel.value);
        if (!type || !type.file_name) return;
        AIKeys.downloadText(type.file_name, code.textContent);
    },

    renderOnboarding() {
        return `
            <div class="auth-page">
                <div class="auth-card">
                    <h1>Подключение MCP</h1>
                    <p class="subtitle">Магазин установлен из InSales</p>
                    <div id="alert"></div>
                    <div id="onboarding-body">
                        <p>Обмениваем код доступа…</p>
                    </div>
                    <p class="link"><a href="/dashboard">Перейти в панель</a></p>
                </div>
            </div>`;
    },

    bindOnboarding() {
        const params = new URLSearchParams(location.search);
        const body = document.getElementById('onboarding-body');

        // Точка повторного входа для авто-восстановления после протухания JWT.
        // Формат сверяется до сохранения; host дополнительно проверяет сервер (400).
        const shop = params.get('shop') || '';
        const insalesId = params.get('insales_id') || '';
        if (/^[a-z0-9.-]+(:\d+)?$/i.test(shop) && /^[a-z0-9_-]+$/i.test(insalesId)) {
            localStorage.setItem('insales_shop', shop);
            localStorage.setItem('insales_id', insalesId);
        }

        // 409 «account conflict» — магазин привязан к другому аккаунту.
        if (params.get('conflict') === '1') {
            body.innerHTML = `
                <div class="alert alert--error"><strong>Магазин уже привязан к другому аккаунту.</strong>
                Смена владельца автоматически невозможна. Войдите в аккаунт-владелец или обратитесь к администратору.</div>
                <p class="link"><a href="/login">🔑 Войти с паролем</a></p>`;
            return;
        }

        const showKey = (apiKey, mcpUrl, connName) => {
            // Пользователь остаётся на экране ключа — return_to сгорает, чтобы не
            // примениться к чужому следующему логину (критик #4).
            sessionStorage.removeItem('return_to');
            const url = mcpUrl || (location.origin + '/mcp');
            const alias = connName || 'mcp-is';
            body.innerHTML = `
                <p><strong>MCP-ключ</strong> (сохраните — показывается один раз; потеряли — перевыпустите в разделе «AI-ключи»):</p>
                <div class="form-group">
                    <input type="text" id="shown-key" readonly value="${esc(apiKey)}">
                </div>
                <p><strong>URL сервера:</strong> <code>${esc(url)}</code></p>
                <p><strong>Имя соединения (алиас):</strong> <code>${esc(alias)}</code></p>
                <button class="btn btn--primary" id="copy-key">📋 Скопировать ключ</button>
                <div style="margin-top:16px">
                    <div class="form-group" style="margin-bottom:8px">
                        <label><strong>Пример конфига для MCP-клиента</strong></label>
                        <select id="onboard-client-type" onchange="Auth.renderOnboardConfig()">
                            <option value="">— Выберите систему —</option>
                        </select>
                    </div>
                    <div id="onboard-config-output" style="display:none">
                        <p id="onboard-file-hint" style="color:var(--muted,#707070);font-size:13px;margin-bottom:8px"></p>
                        <pre style="background:var(--surface-2,#f8f9fa);padding:12px;border-radius:6px;font-size:12px;overflow-x:auto;white-space:pre-wrap"><code id="onboard-config-code"></code></pre>
                        <div style="display:flex;gap:8px;margin-top:8px">
                            <button class="btn btn--ghost btn--sm" onclick="Auth.copyOnboardConfig()">📋 Копировать конфиг</button>
                            <button class="btn btn--ghost btn--sm" id="onboard-download-btn" style="display:none" onclick="Auth.downloadOnboardConfig()">💾 Скачать файл</button>
                        </div>
                    </div>
                </div>`;
            const btn = document.getElementById('copy-key');
            if (btn) btn.addEventListener('click', () => {
                navigator.clipboard.writeText(apiKey);
                Auth.showSuccess('Ключ скопирован');
            });
            Auth._onboardKey = apiKey;
            Auth._onboardUrl = url;
            Auth._onboardAlias = alias;
            Auth._onboardTypes = [];
            API.get('/api/mcp-client-types').then((r) => {
                if (r && r.ok) {
                    Auth._onboardTypes = r.data || [];
                    const sel = document.getElementById('onboard-client-type');
                    if (sel) {
                        Auth._onboardTypes.forEach(t => {
                            sel.innerHTML += `<option value="${esc(t.id)}">${esc(t.name)}</option>`;
                        });
                        const saved = localStorage.getItem('mcp_client_type');
                        if (saved) {
                            sel.value = saved;
                            Auth.renderOnboardConfig();
                        }
                    }
                }
            });
        };

        const stored = localStorage.getItem('fresh_api_key');
        if (stored) {
            const storedAlias = localStorage.getItem('fresh_connection_name') || '';
            showKey(stored, location.origin + '/mcp', storedAlias);
            localStorage.removeItem('fresh_api_key');
            localStorage.removeItem('fresh_connection_name');
            return;
        }
        if (params.get('billing') === 'pending') {
            body.innerHTML = '<div class="alert alert--error"><strong>Текущий период не оплачен.</strong> Данные недоступны для ИИ до оплаты — продлите приложение в личном кабинете InSales.</div><p class="link"><a href="/dashboard">Перейти в панель</a></p>';
            return;
        }
        // Повторный монтаж (bfcache/re-render) при живой сессии — не сжигать код заново.
        if (Auth._onboardExchanged && API.isLoggedIn()) {
            App.goReturnTo();
            return;
        }
        // Обмен кода: одноразовый код приходит в HttpOnly-куке (autologin) или
        // в body (fallback для старых ссылок/кэша JS). В URL кода нет.
        const legacyCode = params.get('code');
        API.post('/api/exchange-code', legacyCode ? { code: legacyCode } : {}).then((res) => {
            if (res && res.ok) {
                API.clearSession();
                API.setToken(res.data.token);
                localStorage.setItem('nickname', res.data.nickname);
                localStorage.setItem('role', res.data.role);
                localStorage.setItem('user_id', res.data.user_id);
                Auth._onboardExchanged = true;
                const forceChange = res.data.require_password_change
                    ? '<p class="link"><a href="/force-change-password">🔑 Задать новый пароль для входа (обязательно)</a></p>'
                    : '';
                if (res.data.api_key) {
                    showKey(res.data.api_key, location.origin + '/mcp', res.data.connection_name || '');
                    // eslint-disable-next-line no-unsanitized/method -- forceChange собирается из статических строк
                    if (forceChange) body.insertAdjacentHTML('beforeend', forceChange);
                } else {
                    // Returning user: rawKey пуст by design — не показывать пугающий
                    // «ключ недоступен», отправить в панель (автологин по вендору).
                    Auth.renderReturning(body, forceChange);
                }
                API.get('/api/shops').then((r) => {
                    if (r && r.ok && App.billingBanner(r.data.items)) {
                        // eslint-disable-next-line no-unsanitized/method -- HTML из App.billingBanner, данные экранированы внутри
                        body.insertAdjacentHTML('afterbegin', App.billingBanner(r.data.items));
                    }
                });
            } else if (API.isLoggedIn()) {
                // Код уже сгорел (reload/back), но сессия жива — просто в панель.
                App.goReturnTo();
            } else {
                // Failure-ветка: return_to сгорает здесь (иначе применится к чужому
                // следующему логину) — критик #4.
                sessionStorage.removeItem('return_to');
                const entry = Auth.insalesEntryURL();
                const retry = entry
                    ? '<p class="link"><button class="btn btn--primary" id="reopen-app">Открыть приложение заново</button></p>'
                    : '';
                // eslint-disable-next-line no-unsanitized/property -- статические строки
                body.innerHTML = '<p>Код недействителен или истёк. Откройте приложение из InSales ещё раз.</p><p class="subtitle">Если сервер перезапускался — просто откройте приложение заново: код действует 2 минуты.</p>' + retry;
                const btn = document.getElementById('reopen-app');
                if (btn) btn.addEventListener('click', () => { location.href = entry; });
            }
        });
    },

    // Returning user после автологина: ключи есть → сразу в панель; ключей нет →
    // честно предложить создать. Состояние «неизвестно» → в панель (сессия уже жива).
    renderReturning(body, forceChange) {
        API.get('/api/ai-keys').then((r) => {
            if (!r) return; // 401 → сессию уже ведёт sessionExpired(), не мешать
            if (!r.ok) {
                App.goReturnTo();
                return;
            }
            const hasKeys = (r.data.items || []).length > 0;
            if (hasKeys && !forceChange) {
                App.goReturnTo();
                return;
            }
            // eslint-disable-next-line no-unsanitized/property -- статический шаблон, данные не вставляются
            body.innerHTML = hasKeys
                ? '<p><strong>Магазин уже подключён.</strong> Ключи и настройки сохранены.</p><p class="link"><a href="/dashboard">Перейти в панель</a></p>'
                : '<p>Ключей пока нет — создайте их в разделе «AI-ключи».</p><p class="link"><a href="/dashboard">Перейти в панель</a></p><p class="link"><a href="/ai-keys">🔑 AI-ключи</a></p>';
            // eslint-disable-next-line no-unsanitized/method -- forceChange собирается из статических строк
            if (hasKeys && forceChange) body.insertAdjacentHTML('beforeend', forceChange);
            sessionStorage.removeItem('return_to');
        });
    },

    bindRegister() {
        document.getElementById('register-form').addEventListener('submit', async (e) => {
            e.preventDefault();
            const body = {
                nickname: document.getElementById('reg-nickname').value,
                email: document.getElementById('reg-email').value,
                phone: document.getElementById('reg-phone').value,
                first_name: document.getElementById('reg-firstname').value,
                last_name: document.getElementById('reg-lastname').value,
            };

            const res = await API.post('/api/register', body);
            if (res && res.ok) {
                if (res.data.require_email) {
                    Auth.showSuccess(res.data.message || 'Подтвердите e-mail — код отправлен на почту.');
                    Auth.renderVerifyCodeForm(res.data.user_id);
                } else {
                    Auth.showSuccess('Регистрация успешна! Теперь войдите.');
                    setTimeout(() => App.navigate('/login'), 1500);
                }
            } else if (res && res.status === 403) {
                Auth.showError('Регистрация закрыта. Обратитесь к администратору.');
            } else {
                Auth.showError(res ? res.data.error : 'Ошибка сервера');
            }
        });
    },

    showError(msg) {
        const el = document.getElementById('alert');
        if (el) el.innerHTML = '<div class="alert alert--error">' + esc(msg) + '</div>';
    },

    showSuccess(msg) {
        const el = document.getElementById('alert');
        if (el) el.innerHTML = '<div class="alert alert--success">' + esc(msg) + '</div>';
    },

    renderForgotPassword() {
        return `
            <div class="auth-page">
                <div class="auth-card">
                    <h1>Восстановление пароля</h1>
                    <p class="subtitle">Введите email для получения ссылки сброса</p>
                    <div id="alert"></div>
                    <form id="forgot-form">
                        <div class="form-group">
                            <label>Email</label>
                            <input type="email" id="forgot-email" required>
                        </div>
                        <button type="submit" class="btn btn--primary" style="width:100%">📧 Отправить</button>
                    </form>
                    <p class="link"><a href="/login">← Вернуться к входу</a></p>
                </div>
            </div>`;
    },

    bindForgotPassword() {
        document.getElementById('forgot-form').addEventListener('submit', async (e) => {
            e.preventDefault();
            const email = document.getElementById('forgot-email').value;
            const res = await API.post('/api/forgot-password', { email });
            if (res && res.ok) {
                Auth.showSuccess(res.data.message || 'Письмо отправлено (проверьте логи сервера)');
            } else {
                Auth.showError(res ? res.data.error : 'Ошибка сервера');
            }
        });
    },

    renderResetPassword() {
        const params = new URLSearchParams(location.search);
        const token = params.get('token') || '';
        return `
            <div class="auth-page">
                <div class="auth-card">
                    <h1>Новый пароль</h1>
                    <p class="subtitle">Введите новый пароль</p>
                    <div id="alert"></div>
                    <form id="reset-form">
                        <input type="hidden" id="reset-token" value="${esc(token)}">
                        <div class="form-group">
                            <label>Новый пароль</label>
                            <input type="password" id="reset-password" required minlength="6" autocomplete="new-password">
                        </div>
                        <div class="form-group">
                            <label>Повторите пароль</label>
                            <input type="password" id="reset-password2" required minlength="6" autocomplete="new-password">
                        </div>
                        <button type="submit" class="btn btn--primary" style="width:100%">💾 Сохранить</button>
                    </form>
                    <p class="link"><a href="/login">← Вернуться к входу</a></p>
                </div>
            </div>`;
    },

    bindResetPassword() {
        document.getElementById('reset-form').addEventListener('submit', async (e) => {
            e.preventDefault();
            const token = document.getElementById('reset-token').value;
            const password = document.getElementById('reset-password').value;
            const password2 = document.getElementById('reset-password2').value;

            if (password !== password2) {
                Auth.showError('Пароли не совпадают');
                return;
            }

            const res = await API.post('/api/reset-password', { token, new_password: password });
            if (res && res.ok) {
                Auth.showSuccess('Пароль обновлён! Теперь войдите.');
                setTimeout(() => App.navigate('/login'), 2000);
            } else {
                Auth.showError(res ? res.data.error : 'Ошибка сервера');
            }
        });
    },

    renderForceChangePassword() {
        return `
            <div class="auth-page">
                <div class="auth-card">
                    <h1>Смена пароля</h1>
                    <p class="subtitle">Вы вошли с дефолтным паролем. Для безопасности необходимо задать новый пароль.</p>
                    <div id="alert"></div>
                    <form id="force-change-form">
                        <div class="form-group">
                            <label>Новый пароль</label>
                            <input type="password" id="force-new-password" required minlength="8" autocomplete="new-password">
                            <small style="color:var(--muted,#707070)">Минимум 8 символов, заглавная буква и цифра</small>
                        </div>
                        <div class="form-group">
                            <label>Повторите пароль</label>
                            <input type="password" id="force-new-password2" required minlength="6" autocomplete="new-password">
                        </div>
                        <button type="submit" class="btn btn--primary" style="width:100%">🔑 Сменить пароль</button>
                    </form>
                </div>
            </div>`;
    },

    bindForceChangePassword() {
        document.getElementById('force-change-form').addEventListener('submit', async (e) => {
            e.preventDefault();
            const password = document.getElementById('force-new-password').value;
            const password2 = document.getElementById('force-new-password2').value;

            if (password !== password2) {
                Auth.showError('Пароли не совпадают');
                return;
            }

            if (password.length < 8) {
                Auth.showError('Пароль должен быть не менее 8 символов');
                return;
            }

            const res = await API.post('/api/force-change-password', {
                new_password: password,
            });

            if (res && res.ok) {
                Auth.showSuccess('Пароль обновлён! Теперь войдите с новым паролем.');
                setTimeout(() => App.navigate('/login'), 2000);
            } else {
                Auth.showError(res ? res.data.error : 'Ошибка сервера');
            }
        });
    }
};
