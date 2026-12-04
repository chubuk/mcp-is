const Shops = {
    async render(page, perPage) {
        page = page || 1;
        perPage = perPage || getPerPage();
        const myRole = localStorage.getItem('role');
        const isAdmin = myRole === 'admin' || myRole === 'super_admin';

        const res = await API.get(`/api/shops?page=${page}&per_page=${perPage}`);
        const data = (res && res.ok) ? res.data : { items: [], total: 0, page: 1, per_page: perPage };
        const shops = data.items || [];
        const total = data.total || 0;

        let rows = '';
        if (shops.length === 0) {
            rows = '<tr><td colspan="7" class="empty">Магазины не добавлены</td></tr>';
        } else {
            shops.forEach(s => {
                const roBadge = s.is_read_only
                    ? '<span style="color:var(--warning,#b85c15);font-weight:600">Только чтение</span>'
                    : s.is_delete_denied
                        ? '<span style="color:var(--warning,#b85c15);font-weight:600">Без удаления</span>'
                        : '<span style="color:var(--success,#27ae60)">Чтение/Запись</span>';
                const pdnBadge = s.pdn_locked
                    ? '<span style="color:var(--success,#27ae60);font-weight:600">ПДн ✅ (тарифом)</span>'
                    : s.pdn_enabled
                        ? '<span style="color:var(--success,#27ae60);font-weight:600">ПДн ✅</span>'
                        : '<span style="color:var(--muted,#707070)">ПДн —</span>';
                const jurBadge = isAdmin && s.jurisdiction ? `<br><small style="color:var(--muted,#707070)">Юрисдикция: ${esc(s.jurisdiction)}</small>` : '';
                rows += `
                    <tr>
                        <td data-label="Магазин"><strong>${esc(s.name || 'Без названия')}</strong><br><small style="color:var(--muted,#707070)">${esc(s.shop_url)}</small>${jurBadge}</td>
                        <td data-label="API Key"><code>${esc(s.api_key_id.substring(0, 12))}...</code></td>
                        <td data-label="По умолчанию">${s.is_default ? 'Да' : 'Нет'}</td>
                        <td data-label="Режим">${roBadge}<br>${pdnBadge}</td>
                        <td data-label="">
                            <div style="display:flex;gap:4px;flex-wrap:nowrap">
                                <button class="btn btn--ghost btn--sm" onclick="Shops.edit('${esc(s.id)}')">✏️ Ред.</button>
                                <button class="btn btn--ghost btn--sm" onclick="Shops.checkAccess('${esc(s.id)}')">🔍 Проверить доступы</button>
                                <button class="btn btn--ghost btn--sm" onclick="Plans.showShopModal('${esc(s.id)}')">💳 Тариф</button>
                                <button class="btn btn--danger btn--sm" onclick="Shops.delete('${esc(s.id)}')">🗑️ Удалить</button>
                            </div>
                        </td>
                    </tr>`;
            });
        }

        const pagination = renderPagination(data.page, total, perPage, 'Shops.goPage');

        return `
            <div class="page-header">
                <div>
                    <h1>Магазины</h1>
                    <p class="desc">Управление подключёнными магазинами InSales</p>
                </div>
                <button class="btn btn--primary" onclick="Shops.showForm()">+ Добавить</button>
            </div>

            <div id="shop-form" style="display:none">
                <div class="card">
                    <div class="card__title">Новый магазин</div>
                    <div id="shop-alert"></div>
                    <form id="add-shop-form">
                        <div class="form-group">
                            <label>Быстрое заполнение из InSales</label>
                            <textarea id="shop-paste" rows="10" style="width:100%;min-height:180px;font-family:monospace;font-size:13px;padding:8px;cursor:text"
                                placeholder="Вставьте данные ключа из InSales:&#10;&#10;Название ключа&#10;Идентификатор&#10;c06a4060214a31ad...&#10;Пароль&#10;802a7fc14bafd094...&#10;Пример URL&#10;https://...@myshop.myinsales.ru/..."></textarea>
                            <div id="paste-status"></div>
                            <small style="color:var(--muted,#707070)">Скопируйте ключ в InSales и вставьте сюда — поля заполнятся автоматически</small>
                        </div>
                        <hr style="border:none;border-top:1px solid var(--border,#eee);margin:12px 0">
                        <div class="form-group">
                            <label>Название магазина *</label>
                            <input type="text" id="shop-name" placeholder="Моя Аптека" required>
                        </div>
                        <div class="form-group">
                            <label>Домен магазина</label>
                            <input type="text" id="shop-url" placeholder="myshop.myinsales.ru" required>
                        </div>
                        <div class="form-group">
                            <label>ID ключа API</label>
                            <input type="text" id="shop-apikey" required>
                        </div>
                        <div class="form-group">
                            <label>Пароль ключа</label>
                            <input type="password" id="shop-apipass" required>
                        </div>
                        <div class="form-group">
                            <label>
                                <input type="checkbox" id="shop-default"> Магазин по умолчанию
                            </label>
                        </div>
                        <div class="form-group">
                            <label>
                                <input type="checkbox" id="shop-readonly" onchange="Shops.syncNoDelete()"> Только чтение (запрет записи)
                            </label>
                        </div>
                        <div class="form-group">
                            <label>
                                <input type="checkbox" id="shop-nodel"> Запрет удаления
                            </label>
                            <span class="form-check-hint">Удалять ничего нельзя, создавать и править — можно</span>
                        </div>
                        <div class="form-group">
                            <label>
                                <input type="checkbox" id="shop-pdn"> Защита персональных данных (152-ФЗ)
                            </label>
                            <span class="form-check-hint">Маскировка email, телефона, ФИО для AI</span>
                        </div>
                        <div id="test-connection-result" style="display:none;margin-bottom:16px"></div>
                        <button type="button" class="btn btn--secondary" onclick="Shops.testConnection()">🔍 Проверить соединение</button>
                        <button type="submit" class="btn btn--primary">💾 Сохранить</button>
                        <button type="button" class="btn btn--ghost" onclick="Shops.hideForm()">✖️ Отмена</button>
                    </form>
                </div>
            </div>

            <div id="edit-shop-form" style="display:none">
                <div class="card">
                    <div class="card__title">Редактирование магазина</div>
                    <div id="edit-shop-alert"></div>
                    <form id="edit-shop-frm">
                        <input type="hidden" id="edit-shop-id">
                        <div class="form-group">
                            <label>Название магазина *</label>
                            <input type="text" id="edit-shop-name" required>
                        </div>
                        <div class="form-group">
                            <label>Домен магазина</label>
                            <input type="text" id="edit-shop-url" required>
                        </div>
                        <div class="form-group">
                            <label>ID ключа API</label>
                            <input type="text" id="edit-shop-apikey" required>
                        </div>
                        <div class="form-group">
                            <label>Пароль ключа <small style="color:var(--success,#1a7f37)" id="edit-shop-apipass-hint"></small></label>
                            <input type="password" id="edit-shop-apipass" data-has-pass="0">
                        </div>
                        <div class="form-group">
                            <label><input type="checkbox" id="edit-shop-default"> Магазин по умолчанию</label>
                        </div>
                        <div class="form-group">
                            <label><input type="checkbox" id="edit-shop-readonly" onchange="Shops.syncNoDelete()"> Только чтение (запрет записи)</label>
                        </div>
                        <div class="form-group">
                            <label><input type="checkbox" id="edit-shop-nodel"> Запрет удаления</label>
                            <span class="form-check-hint">Удалять ничего нельзя, создавать и править — можно</span>
                        </div>
                        <div class="form-group">
                            <label><input type="checkbox" id="edit-shop-pdn"> Защита персональных данных (152-ФЗ)</label>
                            <span class="form-check-hint" id="edit-shop-pdn-hint">Маскировка email, телефона, ФИО для AI</span>
                        </div>
                        <button type="submit" class="btn btn--primary">💾 Сохранить</button>
                        <button type="button" class="btn btn--ghost" onclick="Shops.hideEditForm()">✖️ Отмена</button>
                    </form>
                </div>
            </div>

            <div id="commands-modal" style="display:none">
                <div class="card">
                    <div class="card__title">Права доступа ключа магазина</div>
                    <div id="commands-result"></div>
                    <button class="btn btn--ghost" onclick="document.getElementById('commands-modal').style.display='none'">✖️ Закрыть</button>
                </div>
            </div>

            <div id="plan-modal" style="display:none">
                <div class="card">
                    <div class="card__title">Тариф и оплата</div>
                    <div id="plan-modal-result"></div>
                    <button class="btn btn--ghost" onclick="Plans.closeShopModal()">✖️ Закрыть</button>
                </div>
            </div>

            <div class="card">
                <div class="table-wrap">
                <table class="table">
                    <thead>
                        <tr>
                            <th>Магазин</th>
                            <th>API Key ID</th>
                            <th>По умолчанию</th>
                            <th>Режим</th>
                            <th></th>
                        </tr>
                    </thead>
                    <tbody>${rows}</tbody>
                </table>
                </div>
                ${pagination}
            </div>`;
    },

    showForm() {
        document.getElementById('shop-form').style.display = 'block';
    },

    // «Только чтение» запрещает и удаление — галочка «Запрет удаления» включается и блокируется.
    syncNoDelete() {
        [['shop-readonly', 'shop-nodel'], ['edit-shop-readonly', 'edit-shop-nodel']].forEach(([roId, ndId]) => {
            const ro = document.getElementById(roId);
            const nd = document.getElementById(ndId);
            if (!ro || !nd) return;
            if (ro.checked) {
                nd.checked = true;
                nd.disabled = true;
            } else {
                nd.disabled = false;
            }
        });
    },

    hideForm() {
        document.getElementById('shop-form').style.display = 'none';
    },

    async edit(id) {
        const res = await API.get(`/api/shops?page=1&per_page=100`);
        if (!res || !res.ok) return;
        const shop = (res.data.items || []).find(s => s.id === id);
        if (!shop) return;

        document.getElementById('edit-shop-id').value = shop.id;
        document.getElementById('edit-shop-name').value = shop.name || '';
        document.getElementById('edit-shop-url').value = shop.shop_url || '';
        document.getElementById('edit-shop-apikey').value = shop.api_key_id || '';
        document.getElementById('edit-shop-apipass').value = '';
        const passInput = document.getElementById('edit-shop-apipass');
        passInput.dataset.hasPass = shop.has_password ? '1' : '0';
        document.getElementById('edit-shop-apipass-hint').textContent =
            shop.has_password ? '(сохранён ✓ — оставьте пустым, чтобы не менять)' : '(не задан)';
        document.getElementById('edit-shop-default').checked = shop.is_default;
        document.getElementById('edit-shop-readonly').checked = shop.is_read_only;
        document.getElementById('edit-shop-nodel').checked = shop.is_delete_denied;
        const pdnBox = document.getElementById('edit-shop-pdn');
        const pdnHint = document.getElementById('edit-shop-pdn-hint');
        if (shop.pdn_locked) {
            // Замок тарифа: ПДн включена принудительно (сервер вернёт 409 на отключение).
            pdnBox.checked = true;
            pdnBox.disabled = true;
            pdnHint.textContent = 'Включено тарифом и не может быть отключено';
        } else {
            pdnBox.checked = shop.pdn_enabled;
            pdnBox.disabled = false;
            pdnHint.textContent = 'Маскировка email, телефона, ФИО для AI';
        }
        this.syncNoDelete();

        document.getElementById('edit-shop-form').style.display = 'block';
        document.getElementById('shop-form').style.display = 'none';
    },

    hideEditForm() {
        document.getElementById('edit-shop-form').style.display = 'none';
    },

    parseInsalesData(text) {
        if (!text || text.length < 20) return null;

        const lines = text.split('\n').map(l => l.trim()).filter(l => l);
        const result = {};
        const markers = ['Идентификатор', 'Пароль', 'Формат URL', 'Пример URL', 'Дата подключения'];

        for (let i = 0; i < lines.length; i++) {
            const line = lines[i];
            const next = lines[i + 1];

            // Подписанный формат вручную («Домен:», «ID ключа:», «Пароль:», «Название:»).
            const kv = line.match(/^(Название|Домен|ID\s+ключа|Идентификатор|Пароль)\s*:\s*(.+)$/i);
            if (kv) {
                const k = kv[1].toLowerCase();
                const v = kv[2].trim();
                if (k === 'название') result.name = v;
                else if (k === 'домен') result.shop_url = v.replace(/^https?:\/\//, '').replace(/\/.*$/, '');
                else if (k === 'пароль') result.api_password = v;
                else result.api_key_id = v;
                continue;
            }

            if (line === 'Идентификатор' && next) {
                result.api_key_id = next;
            } else if (line === 'Пароль' && next) {
                result.api_password = next;
            } else if (line === 'Пример URL' && next) {
                const match = next.match(/@([^/]+)\//);
                if (match) result.shop_url = match[1];
            } else if (!result.name && !markers.includes(line) &&
                       !line.includes('http') && !line.includes(':') &&
                       line.length < 50 && line.length > 0) {
                result.name = line;
            }
        }

        return result.api_key_id && result.api_password ? result : null;
    },

    onPasteData() {
        const textarea = document.getElementById('shop-paste');
        if (!textarea) return;

        const self = this;
        const parseAndFill = () => {
            const text = textarea.value;
            const data = self.parseInsalesData(text);
            if (!data) return;

            if (data.name) document.getElementById('shop-name').value = data.name;
            if (data.shop_url) document.getElementById('shop-url').value = data.shop_url;
            if (data.api_key_id) document.getElementById('shop-apikey').value = data.api_key_id;
            if (data.api_password) document.getElementById('shop-apipass').value = data.api_password;

            const statusEl = document.getElementById('paste-status');
            if (statusEl) {
                statusEl.innerHTML = '<div class="alert alert--success">Данные заполнены автоматически! Проверьте и нажмите «Сохранить».</div>';
            }

            textarea.value = '';
        };

        textarea.addEventListener('input', () => {
            clearTimeout(self._parseTimer);
            self._parseTimer = setTimeout(parseAndFill, 800);
        });

        textarea.addEventListener('focus', () => {
            const statusEl = document.getElementById('paste-status');
            if (statusEl) statusEl.innerHTML = '';
        });
    },

    bind() {
        const form = document.getElementById('add-shop-form');
        if (!form) return;

        this.onPasteData();

        form.addEventListener('submit', async (e) => {
            e.preventDefault();
            const f = App.readFields({
                name: ['shop-name', 'trim'],
                shop_url: ['shop-url', 'text'],
                api_key_id: ['shop-apikey', 'text'],
                api_password: ['shop-apipass', 'text'],
                is_default: ['shop-default', 'bool'],
                is_read_only: ['shop-readonly', 'bool'],
                is_delete_denied: ['shop-nodel', 'bool'],
                pdn_enabled: ['shop-pdn', 'bool'],
            });
            if (!f.name) {
                document.getElementById('shop-alert').innerHTML =
                    '<div class="alert alert--error">Название магазина обязательно</div>';
                return;
            }

            const res = await API.post('/api/shops', f);

            if (res && res.ok) {
                App.navigate('/shops');
            } else {
                document.getElementById('shop-alert').innerHTML =
                    '<div class="alert alert--error">' + esc(res ? res.data.error : 'Ошибка') + '</div>';
            }
        });

        // Edit form binding
        const editForm = document.getElementById('edit-shop-frm');
        if (editForm) {
            editForm.addEventListener('submit', async (e) => {
                e.preventDefault();
                const id = document.getElementById('edit-shop-id').value;
                const body = App.readFields({
                    name: ['edit-shop-name', 'trim'],
                    shop_url: ['edit-shop-url', 'text'],
                    api_key_id: ['edit-shop-apikey', 'text'],
                    is_default: ['edit-shop-default', 'bool'],
                    is_read_only: ['edit-shop-readonly', 'bool'],
                    is_delete_denied: ['edit-shop-nodel', 'bool'],
                    pdn_enabled: ['edit-shop-pdn', 'bool'],
                    api_password: ['edit-shop-apipass', 'text'],
                });
                if (!body.name) {
                    document.getElementById('edit-shop-alert').innerHTML =
                        '<div class="alert alert--error">Название магазина обязательно</div>';
                    return;
                }
                if (body.api_password === '') delete body.api_password;

                const res = await API.put('/api/shops/' + id, body);
                if (res && res.ok) {
                    App.navigate('/shops');
                } else {
                    document.getElementById('edit-shop-alert').innerHTML =
                        '<div class="alert alert--error">' + esc(res ? res.data.error : 'Ошибка') + '</div>';
                }
            });
        }
    },

    async delete(id) {
        if (!confirm('Удалить магазин?')) return;
        await API.del('/api/shops/' + id);
        App.navigate('/shops');
    },

    // Текущий снимок «Настройки товаров» (для «Проверить соединение»).
    renderSettings(settings) {
        const entries = Object.entries(settings || {});
        if (!entries.length) return '';
        const rows = entries.map(([key, g]) => {
            const items = g.items || [];
            const names = items.map(i => esc(i.title) + (i.handle ? ` <small><code>${esc(i.handle)}</code></small>` : '')).join(', ');
            return `<tr>
                <td>${esc(g.title || key)}</td>
                <td>${g.error ? '⚠️ ' + esc(g.error) : (names || '—')}</td>
            </tr>`;
        }).join('');
        return `
            <div style="margin:8px 0">
                <strong>Настройки товаров</strong>
                <table class="table">
                    <thead><tr><th>Группа</th><th>Поля</th></tr></thead>
                    <tbody>${rows}</tbody>
                </table>
            </div>`;
    },

    // Дифф «Настройки товаров» с прошлой проверки (для «Проверить доступы»).
    renderSettingsDiff(diff) {
        if (!diff || !diff.length) return '';
        const rows = diff.map(g => {
            const added = (g.added || []).map(i => '+' + esc(i.title)).join(', ');
            const removed = (g.removed || []).map(i => '−' + esc(i.title)).join(', ');
            const changes = [added, removed].filter(Boolean).join(' · ');
            return `<tr>
                <td>${esc(g.title)}</td>
                <td>${esc(g.total)}</td>
                <td>${g.error ? '⚠️ ' + esc(g.error) : (changes || 'без изменений')}</td>
            </tr>`;
        }).join('');
        return `
            <strong>Настройки товаров — изменения с прошлой проверки</strong>
            <table class="table">
                <thead><tr><th>Группа</th><th>Полей</th><th>Изменения</th></tr></thead>
                <tbody>${rows}</tbody>
            </table>`;
    },

    async checkAccess(id) {
        const modal = document.getElementById('commands-modal');
        const result = document.getElementById('commands-result');
        modal.style.display = 'block';
        result.innerHTML = '<div class="alert alert--info">Проверка доступов ключа магазина (25 доменов InSales)...</div>';

        const res = await API.post(`/api/shops/${id}/check-access`);
        if (res && res.ok) {
            const d = res.data;
            const domains = d.domains || [];
            const statusIcon = (s) => s === 'allowed' ? '✅' : s === 'denied' ? '❌' : '❓';
            const statusLabel = (s) => s === 'allowed' ? 'доступно' : s === 'denied' ? 'нет прав' : 'не проверено';
            // eslint-disable-next-line no-unsanitized/property -- map-цепочка; данные экранированы внутри шаблона
            result.innerHTML = `
                <div class="alert alert--${d.credentials_ok ? 'success' : 'error'}">
                    ${d.credentials_ok ? 'Учётные данные подтверждены' : 'Ошибка учётных данных InSales'}
                    <br><small>Проверено: ${esc(d.checked_at)} · Доступно инструментов: ${esc(d.count)}</small>
                    ${d.error ? '<br><small>' + esc(d.error) + '</small>' : ''}
                </div>
                <div style="max-height:400px;overflow-y:auto">
                    <table class="table">
                        <thead><tr><th>Домен</th><th>Статус</th></tr></thead>
                        <tbody>
                            ${domains.map(x => `<tr>
                                <td><code>${esc(x.domain)}</code></td>
                                <td>${statusIcon(x.status)} ${statusLabel(x.status)}</td>
                            </tr>`).join('')}
                        </tbody>
                    </table>
                </div>
                <div style="margin-top:12px">${Shops.renderSettingsDiff(d.settings)}</div>`;
        } else {
            result.innerHTML = '<div class="alert alert--error">' + esc(res ? res.data.error : 'Ошибка') + '</div>';
        }
    },

    async testConnection() {
        const resultEl = document.getElementById('test-connection-result');
        const shopUrl = document.getElementById('shop-url').value.trim();
        const apiKey = document.getElementById('shop-apikey').value.trim();
        const apiPass = document.getElementById('shop-apipass').value.trim();

        if (!shopUrl || !apiKey || !apiPass) {
            resultEl.style.display = 'block';
            resultEl.innerHTML = '<div class="alert alert--error">Заполните домен, ID ключа и пароль</div>';
            return;
        }

        resultEl.style.display = 'block';
        resultEl.innerHTML = '<div class="alert alert--info">Проверка соединения...</div>';

        const res = await API.post('/api/shops/test-connection', {
            shop_url: shopUrl,
            api_key_id: apiKey,
            api_password: apiPass,
        });

        if (res && res.ok && res.data.ok) {
            const shop = res.data.shop;
            // eslint-disable-next-line no-unsanitized/property -- esc() + шаблон собственной renderSettings()
            resultEl.innerHTML = `
                <div class="alert alert--success">
                    <strong>${esc(res.data.message)}</strong><br>
                    Магазин: ${esc(shop.name)}<br>
                    Домен: ${esc(shop.domain)}<br>
                    Валюта: ${esc(shop.currency)}
                </div>
                ${Shops.renderSettings(res.data.settings)}`;
        } else {
            const errMsg = (res && res.data && res.data.error) ? res.data.error : 'Неизвестная ошибка';
            resultEl.innerHTML = '<div class="alert alert--error"><strong>Ошибка соединения:</strong> ' + esc(errMsg) + '</div>';
        }
    },

    goPage(page, perPage) {
        return showPage((p, pp) => Shops.render(p, pp), page, perPage);
    }
};
