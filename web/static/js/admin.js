const Admin = {
    _usersPage: 1,
    _usersQuery: '',
    _usersExemptOnly: false,
    _usersDebounce: null,

    async renderUsers(page, perPage) {
        page = page || 1;
        perPage = perPage || getPerPage();
        const q = this._usersQuery || '';
        const exempt = this._usersExemptOnly ? '&exempt=1' : '';

        const res = await API.get(`/api/admin/users?page=${page}&per_page=${perPage}&q=${encodeURIComponent(q)}${exempt}`);
        const data = (res && res.ok) ? res.data : { items: [], total: 0, page: 1, per_page: perPage };
        const users = data.items || [];
        const total = data.total || 0;

        let rows = '';
        if (users.length === 0) {
            rows = '<tr><td colspan="6" class="empty">Пользователи не найдены</td></tr>';
        } else {
            users.forEach(u => {
                const roleBadge = u.role === 'super_admin' ? '<span style="color:var(--danger,#e74c3c);font-weight:600">Super Admin</span>'
                    : u.role === 'admin' ? '<span style="color:var(--warning,#f39c12);font-weight:600">Admin</span>'
                    : 'User';
                const statusBadge = u.is_active
                    ? '<span style="color:var(--success,#27ae60)">Активен</span>'
                    : '<span style="color:var(--danger,#e74c3c)">Заблокирован</span>';
                const exemptBadge = u.billing_exempt
                    ? '<br><span style="color:var(--success,#27ae60);font-weight:600">Без оплаты 🟢</span>'
                    : '';

                rows += `
                    <tr>
                        <td data-label="Никнейм">${esc(u.nickname)}</td>
                        <td data-label="Email">${esc(u.email || '—')}</td>
                        <td data-label="Роль">${roleBadge}</td>
                        <td data-label="Статус">${statusBadge}${exemptBadge}</td>
                        <td data-label="Создан">${esc(u.created_at ? u.created_at.split('T')[0] : '—')}</td>
                        <td data-label="">
                            <button class="btn btn--ghost btn--sm" onclick="App.navigate('/admin/users/${esc(u.id)}')">👁️ Подробнее</button>
                        </td>
                    </tr>`;
            });
        }

        const pagination = renderPagination(data.page, total, perPage, 'Admin.goUsersPage');

        return `
            <div class="page-header">
                <div>
                    <h1>Пользователи</h1>
                    <p class="desc">Управление пользователями системы</p>
                </div>
                <button class="btn btn--primary" onclick="Admin.showCreateUser()">➕ Добавить пользователя</button>
            </div>
            <div id="create-user-form" style="display:none" class="card">
                <div class="card__title">Новый пользователь</div>
                <div class="form-group">
                    <label>Никнейм *</label>
                    <input type="text" id="cu-nickname" required>
                </div>
                <div class="form-group">
                    <label>Email</label>
                    <input type="email" id="cu-email">
                </div>
                <div class="form-group">
                    <label>Телефон</label>
                    <input type="tel" id="cu-phone">
                </div>
                <div class="form-group">
                    <label>Имя</label>
                    <input type="text" id="cu-firstname">
                </div>
                <div class="form-group">
                    <label>Фамилия</label>
                    <input type="text" id="cu-lastname">
                </div>
                <div class="form-group">
                    <label>Временный пароль * (мин. 8, заглавная буква и цифра)</label>
                    <input type="password" id="cu-password" required minlength="8" autocomplete="new-password">
                </div>
                <div id="create-user-error"></div>
                <div style="display:flex;gap:8px">
                    <button class="btn btn--primary" onclick="Admin.createUser()">Создать</button>
                    <button class="btn btn--ghost" onclick="Admin.hideCreateUser()">Отмена</button>
                </div>
            </div>
            <div class="search-box">
                <input type="text" id="user-search" placeholder="Поиск по никнейму, email, телефону, ФИО..." 
                       value="${esc(this._usersQuery)}" oninput="Admin.onUserSearch(this.value)">
                <label style="white-space:nowrap;margin-left:12px;font-size:13px">
                    <input type="checkbox" id="user-exempt-filter" ${this._usersExemptOnly ? 'checked' : ''} onchange="Admin.onExemptFilter(this.checked)">
                    Только без оплаты
                </label>
            </div>
            <div class="card">
                <div class="table-wrap">
                <table class="table">
                    <thead>
                        <tr>
                            <th>Никнейм</th>
                            <th>Email</th>
                            <th>Роль</th>
                            <th>Статус</th>
                            <th>Создан</th>
                            <th></th>
                        </tr>
                    </thead>
                    <tbody>${rows}</tbody>
                </table>
                </div>
                ${pagination}
            </div>`;
    },

    onExemptFilter(on) {
        this._usersExemptOnly = !!on;
        this._usersPage = 1;
        this.renderUsers(1, getPerPage()).then(html => {
            // eslint-disable-next-line no-unsanitized/property -- шаблон собственной render-функции
            document.getElementById('app').innerHTML = html;
        });
    },

    onUserSearch(value) {
        clearTimeout(this._usersDebounce);
        this._usersDebounce = setTimeout(() => {
            this._usersQuery = value;
            this._usersPage = 1;
            this.renderUsers(1, getPerPage()).then(html => {
                // eslint-disable-next-line no-unsanitized/property -- шаблон собственной render-функции
                document.getElementById('app').innerHTML = html;
                const input = document.getElementById('user-search');
                if (input) {
                    input.focus();
                    input.setSelectionRange(input.value.length, input.value.length);
                }
            });
        }, 700);
    },

    goUsersPage(page, perPage) {
        Admin._usersPage = page;
        return showPage((p, pp) => Admin.renderUsers(p, pp), page, perPage);
    },

    async showUser(id) {
        const res = await API.get('/api/admin/users/' + id);
        if (!res || !res.ok) {
            alert('Пользователь не найден');
            return;
        }
        const u = res.data;
        const myId = localStorage.getItem('user_id');
        const myRole = localStorage.getItem('role');
        const isSuperAdmin = u.role === 'super_admin';
        const isMe = u.id === myId;

        let actions = '';
        if (!isSuperAdmin && !isMe) {
            actions += `
                <button class="btn btn--danger btn--sm" onclick="Admin.deleteUser('${esc(u.id)}')">🗑️ Удалить</button>`;
            if (myRole === 'super_admin' || myRole === 'admin') {
                const canImpersonate = (myRole === 'super_admin') || (myRole === 'admin' && u.role === 'user');
                if (canImpersonate) {
                    actions += `
                        <button class="btn btn--ghost btn--sm" onclick="Admin.impersonate('${esc(u.id)}', '${esc(u.nickname)}')">
                            👤 Войти как ${esc(u.nickname)}
                        </button>`;
                }
            }
            if (myRole === 'super_admin') {
                const newRole = u.role === 'admin' ? 'user' : 'admin';
                actions += `
                    <button class="btn btn--ghost btn--sm" onclick="Admin.changeRole('${esc(u.id)}', '${newRole}')">
                        ${u.role === 'admin' ? '⬇️ Понизить' : '⬆️ Повысить'}
                    </button>`;
            }
            if (u.is_active) {
                actions += `
                    <button class="btn btn--ghost btn--sm" onclick="Admin.blockUser('${esc(u.id)}')">🔒 Заблокировать</button>`;
            } else {
                actions += `
                    <button class="btn btn--ghost btn--sm" onclick="Admin.unblockUser('${esc(u.id)}')">🔓 Разблокировать</button>`;
            }
            if (myRole === 'super_admin' || myRole === 'admin') {
                actions += u.billing_exempt
                    ? `<button class="btn btn--ghost btn--sm" onclick="Admin.toggleBillingExempt('${esc(u.id)}', false)">💳 Вернуть оплату</button>`
                    : `<button class="btn btn--ghost btn--sm" onclick="Admin.toggleBillingExempt('${esc(u.id)}', true)">🟢 Отменить оплату</button>`;
            }
        } else if (isMe) {
            actions = '<span style="color:var(--muted,#707070);font-size:13px">Вы не можете изменить свой профиль через панель управления</span>';
        } else {
            actions = '<span style="color:var(--muted,#707070);font-size:13px">Super Admin защищён от изменений</span>';
        }

        return `
            <div class="page-header">
                <div>
                    <h1>${esc(u.nickname)}</h1>
                    <p class="desc">Просмотр пользователя</p>
                </div>
                <a href="/admin/users" class="btn btn--ghost">← Назад</a>
            </div>
            <div class="card">
                <div class="card__title">Основная информация</div>
                <div class="table-wrap">
                <table class="table">
                    <tr><td><strong>ID</strong></td><td><code>${esc(u.id)}</code></td></tr>
                    <tr><td><strong>Никнейм</strong></td><td>${esc(u.nickname)}</td></tr>
                    <tr><td><strong>Email</strong></td><td>${esc(u.email || '—')}</td></tr>
                    <tr><td><strong>Телефон</strong></td><td>${esc(u.phone || '—')}</td></tr>
                    <tr><td><strong>Имя</strong></td><td>${esc(u.first_name || '—')}</td></tr>
                    <tr><td><strong>Фамилия</strong></td><td>${esc(u.last_name || '—')}</td></tr>
                    <tr><td><strong>Роль</strong></td><td>${esc(u.role)}</td></tr>
                    <tr><td><strong>Статус</strong></td><td>${u.is_active ? 'Активен' : 'Заблокирован'}</td></tr>
                    <tr><td><strong>Оплата</strong></td><td>${u.billing_exempt ? '<span style="color:var(--success,#27ae60);font-weight:600">Не требуется (без оплаты)</span>' : 'По тарифу'}</td></tr>
                    <tr><td><strong>Создан</strong></td><td>${esc(u.created_at || '—')}</td></tr>
                </table>
                </div>
            </div>
            <div class="card">
                <div class="card__title">Действия</div>
                <div style="display:flex;gap:8px;flex-wrap:wrap">${actions}</div>
            </div>`;
    },

    async changeRole(id, newRole) {        if (!confirm('Изменить роль пользователя?')) return;
        const res = await API.put('/api/admin/users/' + id + '/role', { role: newRole });
        if (res && res.ok) {
            App.navigate('/admin/users/' + id);
        } else {
            alert('Ошибка: ' + (res ? res.data.error : 'Сервер недоступен'));
        }
    },

    async blockUser(id) {
        if (!confirm('Заблокировать пользователя?')) return;
        const res = await API.put('/api/admin/users/' + id + '/status', { is_active: false });
        if (res && res.ok) {
            App.navigate('/admin/users/' + id);
        } else {
            alert('Ошибка: ' + (res ? res.data.error : 'Сервер недоступен'));
        }
    },

    async unblockUser(id) {
        if (!confirm('Разблокировать пользователя?')) return;
        const res = await API.put('/api/admin/users/' + id + '/status', { is_active: true });
        if (res && res.ok) {
            App.navigate('/admin/users/' + id);
        } else {
            alert('Ошибка: ' + (res ? res.data.error : 'Сервер недоступен'));
        }
    },

    // Режим без оплаты (billing-exempt): пользователь пользуется приложением бесплатно по своему тарифу
    // (лимиты/наборы/ПДн-замок остаются). Снятие флага — при следующем входе
    // владельца создастся счёт (триал, если не использован).
    async toggleBillingExempt(id, enable) {
        const msg = enable
            ? 'Отменить проверку оплаты для этого пользователя? Тариф и лимиты сохранятся, счёт в InSales создаваться не будет.'
            : 'Вернуть оплату? При следующем входе владельца магазина будет создан счёт InSales (триал 7 дней, если триал не использован).';
        if (!confirm(msg)) return;
        const res = await API.put('/api/admin/users/' + id + '/billing-exempt', { enabled: enable });
        if (res && res.ok) {
            App.navigate('/admin/users/' + id);
        } else {
            alert('Ошибка: ' + (res ? res.data.error : 'Сервер недоступен'));
        }
    },

    async deleteUser(id) {
        if (!confirm('УДАЛИТЬ пользователя? Все его данные будут удалены безвозвратно!')) return;
        const res = await API.del('/api/admin/users/' + id);
        if (res && res.ok) {
            App.navigate('/admin/users');
        } else {
            alert('Ошибка: ' + (res ? res.data.error : 'Сервер недоступен'));
        }
    },

    showCreateUser() {
        const el = document.getElementById('create-user-form');
        if (el) el.style.display = 'block';
    },

    hideCreateUser() {
        const el = document.getElementById('create-user-form');
        if (el) el.style.display = 'none';
    },

    async createUser() {
        const body = {
            nickname: document.getElementById('cu-nickname').value,
            email: document.getElementById('cu-email').value,
            phone: document.getElementById('cu-phone').value,
            first_name: document.getElementById('cu-firstname').value,
            last_name: document.getElementById('cu-lastname').value,
            password: document.getElementById('cu-password').value,
        };
        const res = await API.post('/api/admin/users', body);
        if (res && res.ok) {
            App.navigate('/admin/users/' + res.data.id);
        } else {
            const errEl = document.getElementById('create-user-error');
            if (errEl) errEl.innerHTML = '<div class="alert alert--error">' + esc(res ? res.data.error : 'Сервер недоступен') + '</div>';
        }
    },

    async impersonate(userId, nickname) {
        if (!confirm('Войти как ' + nickname + '? Вы сможете вернуться кнопкой в баннере.')) return;
        const res = await API.post('/api/admin/users/' + userId + '/impersonate');
        if (res && res.ok) {
            API.impersonate(res.data.token, res.data.user_id, res.data.nickname, res.data.role);
            App.navigate('/dashboard');
        } else {
            alert('Ошибка: ' + (res ? res.data.error : 'Сервер недоступен'));
        }
    },

    async renderStats() {
        const res = await API.get('/api/admin/stats');
        const stats = (res && res.ok) ? res.data : {};

        return `
            <div class="page-header">
                <div>
                    <h1>Статистика</h1>
                    <p class="desc">Общая статистика системы</p>
                </div>
            </div>
            <div class="stats-grid stats-grid--3">
                <div class="card">
                    <div class="card__title">Пользователи</div>
                    <div style="font-size:32px;font-weight:700">${stats.total_users || 0}</div>
                </div>
                <div class="card">
                    <div class="card__title">Магазины</div>
                    <div style="font-size:32px;font-weight:700">${stats.total_shops || 0}</div>
                </div>
                <div class="card">
                    <div class="card__title">AI-ключи</div>
                    <div style="font-size:32px;font-weight:700">${stats.total_ai_keys || 0}</div>
                </div>
            </div>`;
    },

    async renderServer() {
        const res = await API.get('/api/admin/server');
        const s = (res && res.ok) ? res.data : {};
        const myRole = localStorage.getItem('role');
        const isSuperAdmin = myRole === 'super_admin';

        let statusClass = 'alert--success';
        let statusText = '✅ Действителен';
        if (s.cert_needs_attention) {
            statusClass = 'alert--error';
            statusText = '⚠️ Обновление не удалось (' + (s.retry_count || 0) + '/10)';
        } else if (s.cert_issuer === 'Self-signed' || !s.cert_issuer) {
            statusClass = 'alert--info';
            statusText = 'ℹ️ Self-signed сертификат';
        }

        const domainField = isSuperAdmin
            ? `<div class="form-group">
                <label>Доменное имя</label>
                <input type="text" id="srv-domain" value="${esc(s.domain || 'localhost')}" placeholder="example.com">
               </div>`
            : `<div class="form-group">
                <label>Доменное имя</label>
                <input type="text" value="${esc(s.domain || 'localhost')}" disabled>
               </div>`;

        const httpsField = isSuperAdmin
            ? `<div class="form-group">
                <label>HTTPS (Let's Encrypt)</label>
                <label><input type="radio" name="srv-https" value="false" ${!s.https_enabled ? 'checked' : ''}> Выключен (self-signed)</label><br>
                <label><input type="radio" name="srv-https" value="true" ${s.https_enabled ? 'checked' : ''}> Включён (Let's Encrypt)</label>
               </div>`
            : `<div class="form-group">
                <label>HTTPS</label>
                <input type="text" value="${esc(s.https_enabled ? 'Let\'s Encrypt' : 'Self-signed')}" disabled>
               </div>`;

        return `
            <div class="page-header">
                <div>
                    <h1>Настройки сервера</h1>
                    <p class="desc">Доменное имя и HTTPS-сертификат</p>
                </div>
            </div>

            <div class="card">
                <div class="card__title">Основные настройки</div>
                <div id="srv-alert"></div>
                ${domainField}
                ${httpsField}
                <div class="form-group">
                    <label>Email для Let's Encrypt</label>
                    <input type="email" id="srv-email" value="${esc(s.letsencrypt_email || '')}" placeholder="admin@example.com" ${!isSuperAdmin ? 'disabled' : ''}>
                </div>
                <div class="form-group">
                    <label>
                        <input type="checkbox" id="srv-auto-renew" ${s.auto_renew !== false ? 'checked' : ''}> Автообновление сертификата
                    </label>
                </div>
                <div class="form-group">
                    <label>Обновлять за (дней до окончания)</label>
                    <input type="number" id="srv-renew-days" value="${esc(s.renew_days_before || 30)}" min="14" max="60" ${!isSuperAdmin ? 'disabled' : ''}>
                </div>
                <div class="form-group">
                    <label>Стоимость подписки, ₽/мес (0 = бесплатно)</label>
                    <input type="number" id="srv-billing-monthly" value="${esc(s.billing_monthly != null ? s.billing_monthly : 0)}" min="0" ${!isSuperAdmin ? 'disabled' : ''}>
                    <small style="color:var(--muted,#707070)">Синхронизируйте с полем «Стоимость» в карточке приложения InSales. Меняет тариф для новых списаний — уже созданный RecurringApplicationCharge не пересоздаётся.</small>
                </div>
                ${isSuperAdmin ? '<button class="btn btn--primary" onclick="Admin.saveServer()">💾 Сохранить</button>' : ''}
            </div>

            <div class="card">
                <div class="card__title">Статус сертификата</div>
                <div class="alert ${statusClass}">${esc(statusText)}</div>
                <div class="table-wrap">
                <table class="table">
                    <tr><td><strong>Тип</strong></td><td>${esc(s.cert_issuer || 'Self-signed')}</td></tr>
                    <tr><td><strong>Домен</strong></td><td>${esc(s.domain || 'localhost')}</td></tr>
                    <tr><td><strong>Истекает</strong></td><td>${s.cert_expires_at ? new Date(s.cert_expires_at).toLocaleDateString('ru-RU') : '—'}</td></tr>
                    ${s.last_renew_error ? `<tr><td><strong>Ошибка</strong></td><td style="color:var(--danger,#e74c3c)">${esc(s.last_renew_error.substring(0, 100))}</td></tr>` : ''}
                    ${s.retry_count > 0 ? `<tr><td><strong>Попыток</strong></td><td>${s.retry_count} / 10</td></tr>` : ''}
                </table>
                </div>
                <div style="margin-top:12px;display:flex;gap:8px;flex-wrap:wrap">
                    <button class="btn btn--secondary" onclick="Admin.issueCert()">📜 Выпустить сертификат</button>
                    <button class="btn btn--ghost" onclick="Admin.renewCert()">🔐 Продлить сертификат</button>
                </div>
            </div>

            <div class="card" id="smtp-section">
                <div class="card__title">Почта (SMTP)</div>
                <div id="smtp-alert"></div>
                <div id="smtp-content">Загрузка...</div>
                <p class="link"><a href="/admin/email">⚙ Настройки SMTP и шаблоны писем</a></p>
            </div>`;
    },

    async loadSMTPStatus() {
        const res = await API.get('/api/admin/smtp/status');
        if (!res || !res.ok) return;
        const s = res.data;
        const el = document.getElementById('smtp-content');
        if (!el) return;

        if (s.disabled) {
            el.innerHTML = `
                <div class="alert alert--info">SMTP не настроен. Письма не отправляются.</div>
                <table class="table">
                    <tr><td><strong>Статус</strong></td><td style="color:var(--warning,#b85c15)">Выключен</td></tr>
                </table>`;
        } else {
            el.innerHTML = `
                <div class="alert alert--success">SMTP настроен и работает</div>
                <table class="table">
                    <tr><td><strong>Статус</strong></td><td style="color:var(--success,#27ae60)">Активен</td></tr>
                    <tr><td><strong>Сервер</strong></td><td>${esc(s.host)}:${esc(s.port)}</td></tr>
                    <tr><td><strong>Отправитель</strong></td><td>${esc(s.from)}</td></tr>
                </table>
                <div style="margin-top:12px">
                    <div class="form-group">
                        <label>Email для теста</label>
                        <input type="email" id="smtp-test-email" placeholder="test@example.com">
                    </div>
                    <button class="btn btn--secondary" onclick="Admin.testSMTP()">📧 Отправить тестовое письмо</button>
                </div>`;
        }
    },

    async testSMTP() {
        const email = document.getElementById('smtp-test-email').value.trim();
        if (!email) {
            document.getElementById('smtp-alert').innerHTML =
                '<div class="alert alert--error">Введите email</div>';
            return;
        }
        const res = await API.post('/api/admin/smtp/test', { email });
        if (res && res.ok) {
            document.getElementById('smtp-alert').innerHTML =
                '<div class="alert alert--success">Тестовое письмо отправлено на ' + esc(email) + '</div>';
        } else {
            document.getElementById('smtp-alert').innerHTML =
                '<div class="alert alert--error">Ошибка: ' + esc(res ? res.data.error : 'Сервер недоступен') + '</div>';
        }
    },

    async saveServer() {
        const f = App.readFields({
            domain: ['srv-domain', 'trim'],
            email: ['srv-email', 'trim'],
            auto_renew: ['srv-auto-renew', 'bool'],
            renew_days: ['srv-renew-days', 'int'],
            billing_monthly: ['srv-billing-monthly', 'int'],
        });
        const https = document.querySelector('input[name="srv-https"]:checked').value === 'true';

        const res = await API.put('/api/admin/server', {
            domain: f.domain,
            https_enabled: https,
            letsencrypt_email: f.email,
            auto_renew: f.auto_renew,
            renew_days_before: f.renew_days || 30,
            billing_monthly: f.billing_monthly || 0,
        });

        if (res && res.ok) {
            document.getElementById('srv-alert').innerHTML =
                '<div class="alert alert--success">Настройки сохранены</div>';
            setTimeout(() => Admin.renderServer().then(html => {
                // eslint-disable-next-line no-unsanitized/property -- шаблон собственной render-функции
                document.getElementById('app').innerHTML = html;
            }), 1000);
        } else {
            document.getElementById('srv-alert').innerHTML =
                '<div class="alert alert--error">' + esc(res ? res.data.error : 'Ошибка') + '</div>';
        }
    },

    async issueCert() {
        if (!confirm('Выпустить сертификат Let\'s Encrypt? Это может занять несколько минут.')) return;
        const res = await API.post('/api/admin/server/cert-issue');
        if (res && res.ok) {
            alert('Запрос на выпуск сертификата отправлен');
            // eslint-disable-next-line no-unsanitized/property -- шаблон собственной render-функции
            Admin.renderServer().then(html => document.getElementById('app').innerHTML = html);
        } else {
            alert('Ошибка: ' + (res ? res.data.error : 'Сервер недоступен'));
        }
    },

    async renewCert() {
        if (!confirm('Продлить сертификат?')) return;
        const res = await API.post('/api/admin/server/cert-renew');
        if (res && res.ok) {
            alert('Запрос на продление отправлен');
        } else {
            alert('Ошибка: ' + (res ? res.data.error : 'Сервер недоступен'));
        }
    },

    async renderPDN() {
        const [settingsRes, logRes, statsRes, jurisRes] = await Promise.all([
            API.get('/api/admin/pdn'),
            API.get('/api/admin/pdn/log?limit=20'),
            API.get('/api/admin/pdn/stats'),
            API.get('/api/admin/pdn/jurisdictions'),
        ]);

        const s = (settingsRes && settingsRes.ok) ? settingsRes.data : {};
        const log = (logRes && logRes.ok) ? logRes.data : { entries: [] };
        const stats = (statsRes && statsRes.ok) ? statsRes.data : {};
        const juris = (jurisRes && jurisRes.ok) ? jurisRes.data : {};

        let logRows = '';
        if (log.entries && log.entries.length > 0) {
            log.entries.forEach(e => {
                logRows += `
                    <tr>
                        <td data-label="Время">${e.timestamp ? new Date(e.timestamp).toLocaleString('ru-RU') : '—'}</td>
                        <td data-label="Команда"><code>${esc(e.tool)}</code></td>
                        <td data-label="Данные">${esc((e.data_types || []).join(', '))}</td>
                        <td data-label="Юрисдикция">${esc(e.jurisdiction || '—')}</td>
                        <td data-label="LLM">${esc(e.llm_provider || '—')}</td>
                        <td data-label="Маска">${e.masked ? '<span style="color:var(--success,#27ae60)">Да</span>' : 'Нет'}</td>
                    </tr>`;
            });
        } else {
            logRows = '<tr><td colspan="6" class="empty">Нет записей за сегодня</td></tr>';
        }

        return `
            <div class="page-header">
                <div>
                    <h1>Персональные данные (152-ФЗ)</h1>
                    <p class="desc">Настройки и журнал доступа к персональным данным</p>
                </div>
            </div>

            <div class="stats-grid">
                <div class="card">
                    <div class="card__title">Всего запросов</div>
                    <div style="font-size:32px;font-weight:700">${stats.total_today || 0}</div>
                </div>
                <div class="card">
                    <div class="card__title">Замаскировано</div>
                    <div style="font-size:32px;font-weight:700;color:var(--success,#27ae60)">${stats.masked_today || 0}</div>
                </div>
            </div>

            <div class="card">
                <div class="card__title">🛡️ АвтоПДн — Юрисдикция и автоматическая защита</div>
                <p style="color:var(--muted,#707070);font-size:13px;margin-bottom:12px">Система автоматически включает защиту ПДн если магазин в юрисдикции РФ, а LLM-провайдер иностранный (152-ФЗ).</p>
                <div style="display:flex;gap:12px;flex-wrap:wrap;margin-bottom:12px">
                    <div class="card" style="flex:1;min-width:120px;text-align:center">
                        <div style="font-size:24px">🇷🇺</div>
                        <div style="font-size:20px;font-weight:700">${juris.jurisdictions ? (juris.jurisdictions.RU || 0) : 0}</div>
                        <div style="font-size:12px;color:var(--muted,#707070)">Россия</div>
                    </div>
                    <div class="card" style="flex:1;min-width:120px;text-align:center">
                        <div style="font-size:24px">🇰🇿</div>
                        <div style="font-size:20px;font-weight:700">${juris.jurisdictions ? (juris.jurisdictions.KZ || 0) : 0}</div>
                        <div style="font-size:12px;color:var(--muted,#707070)">Казахстан</div>
                    </div>
                    <div class="card" style="flex:1;min-width:120px;text-align:center">
                        <div style="font-size:24px">🇧🇾</div>
                        <div style="font-size:20px;font-weight:700">${juris.jurisdictions ? (juris.jurisdictions.BY || 0) : 0}</div>
                        <div style="font-size:12px;color:var(--muted,#707070)">Беларусь</div>
                    </div>
                    <div class="card" style="flex:1;min-width:120px;text-align:center">
                        <div style="font-size:24px">🌍</div>
                        <div style="font-size:20px;font-weight:700">${juris.jurisdictions ? (juris.jurisdictions.INTL || 0) : 0}</div>
                        <div style="font-size:12px;color:var(--muted,#707070)">Международные</div>
                    </div>
                </div>
                <div style="display:flex;gap:16px;font-size:13px;color:var(--muted,#555)">
                    <span>🛡️ АвтоПДн: <strong>${juris.auto_protected || 0}</strong> запросов</span>
                    <span>✋ Ручная: <strong>${juris.manual_protected || 0}</strong> запросов</span>
                </div>
            </div>

            <div class="card">
                <div class="card__title">Настройки</div>
                <div id="pdn-alert"></div>
                <div class="form-group">
                    <label>
                        <input type="checkbox" id="pdn-enabled" ${s.enabled ? 'checked' : ''}> Контроль персональных данных
                    </label>
                </div>
                <div class="form-group">
                    <label>
                        <input type="checkbox" id="pdn-log" ${s.log ? 'checked' : ''}> Логирование доступа
                    </label>
                </div>
                <div class="form-group">
                    <label>
                        <input type="checkbox" id="pdn-mask" ${s.mask_pii ? 'checked' : ''}> Маскировка ПДн
                    </label>
                </div>
                <div class="form-group">
                    <label>
                        <input type="checkbox" id="pdn-auto" ${s.auto_protect !== false ? 'checked' : ''}> АвтоПДн (автоматическая защита для РФ + иностранных LLM)
                    </label>
                    <span class="form-check-hint">Отключите для тестирования. В .env: PDN_AUTO_PROTECT=false</span>
                </div>
                <button class="btn btn--primary" onclick="Admin.savePDN()">💾 Сохранить</button>
            </div>

            <div class="card">
                <div class="card__title">Журнал доступа к ПДн (сегодня)</div>
                <div class="table-wrap">
                <table class="table">
                    <thead>
                        <tr>
                            <th>Время</th>
                            <th>Команда</th>
                            <th>Данные</th>
                            <th>Юрисдикция</th>
                            <th>LLM</th>
                            <th>Маска</th>
                        </tr>
                    </thead>
                    <tbody>${logRows}</tbody>
                </table>
                </div>
            </div>`;
    },

    async savePDN() {
        const f = App.readFields({
            enabled: ['pdn-enabled', 'bool'],
            log: ['pdn-log', 'bool'],
            mask_pii: ['pdn-mask', 'bool'],
            auto_protect: ['pdn-auto', 'bool'],
        });

        const res = await API.put('/api/admin/pdn', f);

        if (res && res.ok) {
            document.getElementById('pdn-alert').innerHTML =
                '<div class="alert alert--success">Настройки сохранены</div>';
            setTimeout(() => Admin.renderPDN().then(html => {
                // eslint-disable-next-line no-unsanitized/property -- шаблон собственной render-функции
                document.getElementById('app').innerHTML = html;
            }), 1000);
        } else {
            document.getElementById('pdn-alert').innerHTML =
                '<div class="alert alert--error">' + esc(res ? res.data.error : 'Ошибка') + '</div>';
        }
    },

    // ==================== BACKUP ====================

    _backupLogPage: 1,
    _incidentsPage: 1,

    async renderBackup(logPage, incPage) {
        logPage = logPage || Admin._backupLogPage || 1;
        incPage = incPage || Admin._incidentsPage || 1;
        const perPage = getPerPage();

        const [statusRes, logRes, incidentsRes, settingsRes, filesRes] = await Promise.all([
            API.get('/api/admin/backup/status'),
            API.get(`/api/admin/backup/log?page=${logPage}&per_page=${perPage}`),
            API.get(`/api/admin/backup/incidents?page=${incPage}&per_page=${perPage}`),
            API.get('/api/admin/backup'),
            API.get('/api/admin/backup/files'),
        ]);

        const status = (statusRes && statusRes.ok) ? statusRes.data : {};
        const log = (logRes && logRes.ok) ? logRes.data : { entries: [], total: 0, page: 1, per_page: perPage };
        const incidents = (incidentsRes && incidentsRes.ok) ? incidentsRes.data : { incidents: [], total: 0, page: 1, per_page: perPage };
        const settings = (settingsRes && settingsRes.ok) ? settingsRes.data : {};
        const filesData = (filesRes && filesRes.ok) ? filesRes.data : { files: [], total: 0 };

        // Stats
        const lastBackup = status.last_backup;
        const lastBackupTime = lastBackup ? new Date(lastBackup.timestamp).toLocaleString('ru-RU') : 'Нет данных';
        const lastBackupStatus = lastBackup ? (lastBackup.status === 'ok' ? '<span style="color:var(--success,#27ae60)">OK</span>' : '<span style="color:var(--danger,#e74c3c)">Ошибка</span>') : '—';
        const totalBackups = status.total_backups || 0;
        const load = status.load_5m ? status.load_5m.toFixed(2) : '0.00';

        // Log rows
        let logRows = '';
        if (!log.entries || log.entries.length === 0) {
            logRows = '<tr><td colspan="6" class="empty">Нет записей</td></tr>';
        } else {
            log.entries.forEach(e => {
                const statusClass = e.status === 'ok' ? 'color:var(--success,#27ae60)' : e.status === 'error' ? 'color:var(--danger,#e74c3c)' : 'color:var(--warning,#f39c12)';
                const size = e.size_bytes ? (e.size_bytes / 1024 / 1024).toFixed(1) + ' MB' : '—';
                const time = new Date(e.timestamp).toLocaleString('ru-RU');
                logRows += `
                    <tr>
                        <td data-label="Время">${time}</td>
                        <td data-label="Статус"><span style="${statusClass}">${esc(e.status)}</span></td>
                        <td data-label="Размер">${size}</td>
                        <td data-label="Нагрузка">${esc(e.load_5m || '—')}</td>
                        <td data-label="Длительность">${e.duration_ms ? e.duration_ms + 'мс' : '—'}</td>
                        <td data-label="Ошибка">${esc(e.error_msg || '—')}</td>
                    </tr>`;
            });
        }
        const logPagination = renderPagination(log.page || logPage, log.total || 0, log.per_page || perPage, 'Admin.goBackupLogPage');

        // Incidents rows
        let incidentRows = '';
        if (!incidents.incidents || incidents.incidents.length === 0) {
            incidentRows = '<tr><td colspan="5" class="empty">Нет инцидентов</td></tr>';
        } else {
            incidents.incidents.forEach(i => {
                const sevClass = i.severity === 'critical' ? 'color:var(--danger,#e74c3c)' : i.severity === 'warning' ? 'color:var(--warning,#f39c12)' : 'color:var(--info,#3498db)';
                const time = new Date(i.timestamp).toLocaleString('ru-RU');
                incidentRows += `
                    <tr>
                        <td data-label="Время">${time}</td>
                        <td data-label="Тип">${esc(i.type)}</td>
                        <td data-label="Серьёзность"><span style="${sevClass}">${esc(i.severity)}</span></td>
                        <td data-label="Сообщение">${esc(i.message)}</td>
                        <td data-label="">${i.resolved ? '✅' : ''}</td>
                    </tr>`;
            });
        }
        const incPagination = renderPagination(incidents.page || incPage, incidents.total || 0, incidents.per_page || perPage, 'Admin.goIncidentsPage');

        return `
            <div class="page-header">
                <div>
                    <h1>Бэкапы</h1>
                    <p class="desc">Мониторинг и управление резервными копиями</p>
                </div>
            </div>

            <div class="stats-grid">
                <div class="card">
                    <div class="card__title">Последний бэкап</div>
                    <div style="font-size:24px;font-weight:700">${lastBackupTime}</div>
                    <div style="margin-top:8px">${lastBackupStatus}</div>
                </div>
                <div class="card">
                    <div class="card__title">Всего бэкапов</div>
                    <div style="font-size:32px;font-weight:700">${totalBackups}</div>
                </div>
                <div class="card">
                    <div class="card__title">Нагрузка (5min)</div>
                    <div style="font-size:32px;font-weight:700">${load}</div>
                </div>
                <div class="card">
                    <div class="card__title">Файлов на диске</div>
                    <div style="font-size:32px;font-weight:700">${filesData.total || 0}</div>
                </div>
            </div>

            <details class="card" style="margin-top:24px">
                <summary style="cursor:pointer;font-weight:600;padding:16px">❓ Как это работает</summary>
                <div style="padding:0 16px 16px;color:var(--muted,#555);line-height:1.7">
                    <p><strong>Бэкап</strong> — снэпшот PostgreSQL (pg_basebackup или pg_dump) в файлы на диске сервера. Каждый файл снабжён контрольной суммой <code>.sha256</code>.</p>
                    <p><strong>Проверить</strong> — целостность архива (gzip/tar/контрольная сумма) без каких-либо изменений в базе.</p>
                    <p><strong>Восстановить</strong> — заменяет ТЕКУЩУЮ базу данных содержимым выбранного файла. Перед восстановлением автоматически создаётся страховочный дамп текущей базы (<code>pre_restore_*.sql.gz</code>): если что-то пойдёт не так, система откатится к нему. Примерное время простоя — 2–5 минут: сайт и MCP-сервер будут недоступны.</p>
                    <p><strong>Копировать команду</strong> — CLI-фолбэк для восстановления с хоста: <code>/opt/mcp-is/scripts/backup.sh --restore &lt;файл&gt;</code> (запускать от имени root на сервере, не из контейнера).</p>
                </div>
            </details>

            <div class="card" style="margin-top:24px">
                <div class="card__title">Файлы бэкапов на диске</div>
                <div id="restore-alert"></div>
                <div class="table-wrap">
                <table class="table">
                    <thead><tr><th>Файл</th><th>Дата</th><th>Тип</th><th>Размер</th><th>Контрольная сумма</th><th></th></tr></thead>
                    <tbody>
                    ${(!filesData.files || filesData.files.length === 0) ? '<tr><td colspan="6" class="empty">Файлов нет</td></tr>' : filesData.files.map(f => `
                        <tr data-file="${esc(f.name)}">
                            <td data-label="Файл"><code>${esc(f.name)}</code></td>
                            <td data-label="Дата">${new Date(f.mod_time).toLocaleString('ru-RU')}</td>
                            <td data-label="Тип">${f.kind === 'tar' ? 'снэпшот' : 'SQL-дамп'}</td>
                            <td data-label="Размер">${(f.size_bytes / 1024 / 1024).toFixed(1)} MB</td>
                            <td data-label="Контрольная сумма">${f.has_sha256 ? '<span style="color:var(--success,#27ae60)">✓ есть</span>' : '<span style="color:var(--muted,#999)">—</span>'}</td>
                            <td data-label="">
                                <button class="btn btn--ghost btn--sm" onclick="Admin.verifyBackupFile('${esc(f.name)}')">🔍 Проверить</button>
                                ${Admin.RESTORE_UI_ENABLED ? `<button class="btn btn--ghost btn--sm" style="color:var(--danger,#e74c3c)" onclick="Admin.confirmRestore('${esc(f.name)}')">⚠️ Восстановить</button>` : ''}
                                <button class="btn btn--ghost btn--sm" onclick="Admin.copyRestoreCommand('${esc(f.name)}')">📋 Копировать команду</button>
                            </td>
                        </tr>`).join('')}
                    </tbody>
                </table>
                </div>
            </div>

            <div class="card" style="margin-top:24px">
                <div class="card__title">Настройки</div>
                <div id="backup-alert"></div>
                <div style="display:grid;grid-template-columns:1fr 1fr;gap:16px">
                    <div class="form-group">
                        <label>Метод</label>
                        <select id="backup-method" class="input">
                            <option value="pg_basebackup" ${settings.method === 'pg_basebackup' ? 'selected' : ''}>pg_basebackup (файловый снэпшот)</option>
                            <option value="pg_dump" ${settings.method === 'pg_dump' ? 'selected' : ''}>pg_dump (SQL-дамп)</option>
                        </select>
                    </div>
                    <div class="form-group">
                        <label>Интервал (часов)</label>
                        <select id="backup-interval" class="input">
                            <option value="6" ${settings.interval_hours === 6 ? 'selected' : ''}>6 часов</option>
                            <option value="12" ${settings.interval_hours === 12 ? 'selected' : ''}>12 часов</option>
                            <option value="24" ${settings.interval_hours === 24 ? 'selected' : ''}>24 часа</option>
                        </select>
                    </div>
                    <div class="form-group">
                        <label>Хранение (дней)</label>
                        <input type="number" id="backup-retention" class="input" value="${esc(settings.retention_days || 14)}" min="1" max="365">
                    </div>
                    <div class="form-group">
                        <label>Макс. нагрузка CPU (%)</label>
                        <input type="number" id="backup-load" class="input" value="${esc(settings.max_load_pct || 50)}" min="10" max="100">
                    </div>
                </div>
                <div style="margin-top:16px;display:flex;gap:8px">
                    <button class="btn btn--primary" onclick="Admin.saveBackup()">💾 Сохранить</button>
                    <button class="btn btn--ghost" onclick="Admin.runBackup()">▶️ Бэкап сейчас</button>
                </div>
            </div>

            <div class="card" style="margin-top:24px">
                <div class="card__title">Журнал бэкапов</div>
                <div class="table-wrap">
                    <table class="table">
                        <thead>
                            <tr>
                                <th>Время</th>
                                <th>Статус</th>
                                <th>Размер</th>
                                <th>Нагрузка</th>
                                <th>Длительность</th>
                                <th>Ошибка</th>
                            </tr>
                        </thead>
                        <tbody>${logRows}</tbody>
                    </table>
                </div>
                ${logPagination}
            </div>

            <div class="card" style="margin-top:24px">
                <div class="card__title">Инциденты</div>
                <div class="table-wrap">
                    <table class="table">
                        <thead>
                            <tr>
                                <th>Время</th>
                                <th>Тип</th>
                                <th>Серьёзность</th>
                                <th>Сообщение</th>
                                <th></th>
                            </tr>
                        </thead>
                        <tbody>${incidentRows}</tbody>
                    </table>
                </div>
                ${incPagination}
            </div>`;
    },

    goBackupLogPage(page, perPage) {
        Admin._backupLogPage = page;
        return showPage(() => Admin.renderBackup(page, Admin._incidentsPage), page, perPage);
    },

    goIncidentsPage(page, perPage) {
        Admin._incidentsPage = page;
        return showPage(() => Admin.renderBackup(Admin._backupLogPage, page), page, perPage);
    },

    async saveBackup() {
        const method = document.getElementById('backup-method').value;
        const interval = parseInt(document.getElementById('backup-interval').value);
        const retention = parseInt(document.getElementById('backup-retention').value);
        const load = parseInt(document.getElementById('backup-load').value);

        const res = await API.put('/api/admin/backup', {
            method: method,
            interval_hours: interval,
            retention_days: retention,
            max_load_pct: load,
        });

        if (res && res.ok) {
            document.getElementById('backup-alert').innerHTML =
                '<div class="alert alert--success">Настройки сохранены</div>';
            setTimeout(() => Admin.renderBackup(Admin._backupLogPage, Admin._incidentsPage).then(html => {
                // eslint-disable-next-line no-unsanitized/property -- шаблон собственной render-функции
                document.getElementById('app').innerHTML = html;
            }), 1000);
        } else {
            document.getElementById('backup-alert').innerHTML =
                '<div class="alert alert--error">' + esc(res ? res.data.error : 'Ошибка') + '</div>';
        }
    },

    async runBackup() {
        if (!confirm('Запустить бэкап сейчас?')) return;

        const res = await API.post('/api/admin/backup/run');
        if (res && res.ok) {
            document.getElementById('backup-alert').innerHTML =
                '<div class="alert alert--success">Бэкап запущен</div>';
        } else {
            document.getElementById('backup-alert').innerHTML =
                '<div class="alert alert--error">' + esc(res ? res.data.error : 'Ошибка') + '</div>';
        }
    },

    // Флаг GATE: кнопка «Восстановить» скрыта, пока restore-скрипт не пройдёт
    // 9 сценариев проверки оплаты на одноразовой среде (план 1792935551187-eager-canyon).
    // GATE пройден 2026-10-30 — см. план 1793355392246-quick-cactus, §GATE evidence.
    RESTORE_UI_ENABLED: true,

    async verifyBackupFile(name) {
        const alert = document.getElementById('restore-alert');
        alert.innerHTML = '<div class="alert alert--info">Проверка «' + esc(name) + '»…</div>';
        const res = await API.post('/api/admin/backup/files/' + encodeURIComponent(name) + '/verify');
        if (res && res.ok && res.data.result === 'readable') {
            alert.innerHTML = '<div class="alert alert--success">✅ «' + esc(name) + '» — архив целый</div>';
        } else {
            alert.innerHTML = '<div class="alert alert--error">❌ «' + esc(name) + '» — архив повреждён или нечитаем</div>';
        }
    },

    copyRestoreCommand(name) {
        const cmd = 'sudo /opt/mcp-is/scripts/backup.sh --restore /opt/mcp-is/backups/' + name;
        navigator.clipboard.writeText(cmd).then(() => {
            document.getElementById('restore-alert').innerHTML =
                '<div class="alert alert--success">Команда скопирована: <code>' + esc(cmd) + '</code></div>';
        });
    },

    confirmRestore(name) {
        document.getElementById('restore-alert').innerHTML = `
            <div class="alert alert--error">
                <strong>⚠️ ВНИМАНИЕ!</strong>
                Восстановление из «<code>${esc(name)}</code>» <strong>заменит текущую базу данных</strong>.
                Сайт и MCP-сервер будут недоступны 2–5 минут.<br>
                Перед восстановлением автоматически будет создан страховочный дамп текущей базы.
                <div style="margin-top:12px;display:flex;gap:8px">
                    <button class="btn btn--primary" style="background:var(--danger,#e74c3c)" onclick="Admin.doRestore(${esc(JSON.stringify(name))})">ВОССТАНОВИТЬ</button>
                    <button class="btn btn--ghost" onclick="Admin.renderBackup()">Отмена</button>
                </div>
            </div>`;
    },

    async doRestore(name) {
        const alert = document.getElementById('restore-alert');
        alert.innerHTML = '<div class="alert alert--info">Запуск восстановления…</div>';
        const res = await API.post('/api/admin/backup/restore', { file: name });
        if (res && res.status === 202) {
            alert.innerHTML = '<div class="alert alert--info">🔄 Восстановление запущено. Статус обновляется автоматически.</div>';
            Admin.pollRestoreStatus();
        } else {
            alert.innerHTML = '<div class="alert alert--error">' + esc(res ? res.data.error : 'Не удалось запустить восстановление') + '</div>';
        }
    },

    async pollRestoreStatus() {
        const alert = document.getElementById('restore-alert');
        const tick = async () => {
            const res = await API.get('/api/admin/backup/restore/status');
            const s = (res && res.ok) ? res.data : { state: 'idle' };
            const labels = {
                running: '🔄 Выполняется (' + (s.phase || '') + ')…',
                restored: '✅ Восстановление завершено успешно',
                'restored-previous': '⚠️ Был сбой — выполнен откат к предыдущему состоянию',
                corrupt: '❌ Архив повреждён — восстановление отменено',
                failed: '❌ Ошибка: ' + (s.error || ''),
                FATAL: '❌ КРИТИЧНО: ' + (s.error || '') + ' — см. INSTALL «Если восстановление не удалось»',
            };
            if (alert && labels[s.state]) {
                alert.innerHTML = '<div class="alert ' + esc(s.state === 'restored' ? 'alert--success' : s.state === 'running' ? 'alert--info' : 'alert--error') + '">' + esc(labels[s.state]) + '</div>';
            }
            if (s.state === 'running') setTimeout(tick, 5000);
        };
        tick();
    }
};
