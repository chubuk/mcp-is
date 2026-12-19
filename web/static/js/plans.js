// Plans — тарифы и оплата: админ-вкладка (CRUD, сброс триала, расхождения цены)
// и модалка тарифа магазина (usage, выбор тарифа, confirmation_url).
const Plans = {
    _plansCache: null,

    async plans(force) {
        if (this._plansCache && !force) return this._plansCache;
        const res = await API.get('/api/plans');
        this._plansCache = (res && res.ok) ? res.data : [];
        return this._plansCache;
    },

    fmtMoney(v) {
        return Number(v || 0).toLocaleString('ru-RU') + ' ₽/мес';
    },

    fmtLimit(v) {
        return Number(v || 0) === 0 ? 'безлимит' : Number(v).toLocaleString('ru-RU') + ' вызовов/мес';
    },

    fmtKeys(v) {
        return Number(v || 0) === 0 ? 'безлимит' : String(v);
    },

    // Список инструментов с пробелами после запятых — читается и переносится по словам.
    toolsList(p) {
        const csv = String(p.allowed_tools || '').trim();
        if (!csv) return 'все';
        return csv.split(',').map(s => s.trim()).filter(Boolean).join(', ');
    },

    // Группы инструментов для матрицы тарифа (группа service всегда доступна — не в матрице).
    TOOL_GROUPS: [
        ['catalog', 'Каталог товаров'],
        ['seo', 'SEO'],
        ['properties', 'Свойства и характеристики'],
        ['categories_collections', 'Категории и коллекции'],
        ['orders', 'Заказы'],
        ['clients', 'Клиенты'],
        ['blog', 'Блог'],
        ['pages', 'Страницы'],
        ['menus_nav', 'Меню и навигация'],
        ['reviews', 'Отзывы'],
        ['discounts', 'Скидки и промокоды'],
        ['delivery_payments', 'Доставка и оплата'],
        ['warehouse_prices', 'Склады и цены'],
        ['files', 'Файлы'],
        ['domains', 'Домены'],
        ['shop_settings', 'Настройки магазина'],
        ['user_tasks', 'Задачи пользователя'],
        ['webhooks_integrations', 'Вебхуки и интеграции'],
        ['apps_billing', 'Приложения и счета'],
    ],

    _toolState: null,

    // CSV → состояние матрицы (class:/group: токены; неизвестное — в extra).
    _parseToolState(csv) {
        const st = {
            restrict: !!String(csv || '').trim(),
            cls: { read: false, write: false, delete: false },
            groups: {},
            extra: [],
        };
        this.TOOL_GROUPS.forEach(([g]) => { st.groups[g] = { read: false, write: false, delete: false }; });
        if (!st.restrict) return st;
        String(csv).split(',').map(s => s.trim()).filter(Boolean).forEach(tok => {
            if (tok.startsWith('class:')) {
                const c = tok.slice(6);
                if (['read', 'write', 'delete'].includes(c)) st.cls[c] = true;
                else st.extra.push(tok);
            } else if (tok.startsWith('group:')) {
                const parts = tok.slice(6).split(':');
                const g = parts[0], c = parts[1];
                if (!st.groups[g]) { st.extra.push(tok); return; }
                if (!c) st.groups[g] = { read: true, write: true, delete: true };
                else if (['read', 'write', 'delete'].includes(c)) st.groups[g][c] = true;
                else st.extra.push(tok);
            } else st.extra.push(tok);
        });
        return st;
    },

    _csvFromToolState(st, extras) {
        if (!st.restrict) return '';
        const toks = [];
        ['read', 'write', 'delete'].forEach(c => { if (st.cls[c]) toks.push('class:' + c); });
        this.TOOL_GROUPS.forEach(([g]) => {
            const s = st.groups[g];
            if (s.read && s.write && s.delete) toks.push('group:' + g);
            else ['read', 'write', 'delete'].forEach(c => { if (s[c]) toks.push('group:' + g + ':' + c); });
        });
        (extras || st.extra || []).forEach(t => toks.push(t));
        return toks.join(', '); // с пробелами — сервер TrimSpace'ит, человек читает
    },

    _toolMatrixHTML(st) {
        const cell = (g, c) => `<input type="checkbox" aria-label="${esc(g)} ${esc(c)}" ${st.groups[g][c] ? 'checked' : ''} onchange="Plans._toolToggle('${esc(g)}','${esc(c)}',this.checked)">`;
        const rows = this.TOOL_GROUPS.map(([g, label]) => `
            <tr><td data-label="Группа">${esc(label)}</td>
            <td data-label="Чтение">${cell(g, 'read')}</td>
            <td data-label="Запись">${cell(g, 'write')}</td>
            <td data-label="Удаление">${cell(g, 'delete')}</td></tr>`).join('');
        // Глобальная строка классов (class:*-токены): иначе пресеты «Только чтение /
        // Классика / Всё» включают чтение, а матрица этого не показывает.
        const clsCell = c => `<input type="checkbox" aria-label="все группы ${esc(c)}" ${st.cls[c] ? 'checked' : ''} onchange="Plans._clsToggle('${esc(c)}',this.checked)">`;
        const globalRow = `<tr style="font-weight:600"><td data-label="Группа">Все группы (глобально)</td>
            <td data-label="Чтение">${clsCell('read')}</td>
            <td data-label="Запись">${clsCell('write')}</td>
            <td data-label="Удаление">${clsCell('delete')}</td></tr>`;
        // eslint-disable-next-line no-unsanitized/property -- esc() в шаблоне
        document.getElementById('plan-tools-matrix').innerHTML = `<div class="table-wrap"><table class="table">
            <thead><tr><th>Группа</th><th>Чтение</th><th>Запись</th><th>Удаление</th></tr></thead>
            <tbody>${globalRow}${rows}</tbody></table></div>`;
    },

    _clsToggle(c, on) {
        this._toolState.cls[c] = on;
        this._syncToolCSV();
    },

    _toolToggle(g, c, on) {
        this._toolState.groups[g][c] = on;
        this._syncToolCSV();
    },

    _onRestrict(on) {
        this._toolState.restrict = on;
        document.getElementById('plan-tools-block').style.display = on ? 'block' : 'none';
        if (on && this._csvFromToolState(this._toolState, this._extraTokens()) === '') {
            this._preset('classic'); // осмысленный дефолт вместо пустого запрета всего
        } else {
            this._syncToolCSV();
        }
    },

    _extraTokens() {
        return (document.getElementById('plan-tools-extra').value || '').split(',').map(s => s.trim()).filter(Boolean);
    },

    _syncToolCSV() {
        document.getElementById('plan-tools').value = this._csvFromToolState(this._toolState, this._extraTokens());
    },

    _preset(kind) {
        const st = this._toolState;
        st.cls = { read: false, write: false, delete: false };
        this.TOOL_GROUPS.forEach(([g]) => { st.groups[g] = { read: false, write: false, delete: false }; });
        if (kind === 'read' || kind === 'classic' || kind === 'all') st.cls.read = true;
        if (kind === 'all') { st.cls.write = true; st.cls.delete = true; }
        if (kind === 'classic') ['catalog', 'orders', 'clients'].forEach(g => { st.groups[g].write = true; });
        this._toolMatrixHTML(st);
        this._syncToolCSV();
    },

    // JS-зеркало mcp.PlanAllowsTool: серинг в редакторе политики ИИ-ключа.
    // Сервер — источник правды (зеркало только для UX); квирки повторять 1-в-1:
    // trim='' = все; prefix* по HasPrefix; group:g:* НЕ матчится; service всегда;
    // неизвестное имя fail-closed (meta по умолчанию — как ToolMetaFor).
    toolAllowedByPlan(csv, name, meta) {
        if (!String(csv || '').trim()) return true;
        const m = meta || { group: 'unknown', class: 'delete' };
        if (m.group === 'service') return true;
        return String(csv).split(',').some(entryRaw => {
            const entry = entryRaw.trim();
            if (!entry) return false;
            if (entry === name) return true;
            if (entry.endsWith('*') && name.startsWith(entry.slice(0, -1))) return true;
            if (entry.startsWith('class:')) return entry.slice(6) === m.class;
            if (entry.startsWith('group:')) {
                const parts = entry.slice(6).split(':');
                if (parts[0] !== m.group) return false;
                return parts.length === 1 || parts[1] === m.class;
            }
            return false;
        });
    },

    // Кэш плана магазина (map по shopID) для серения политики; сбрасывается
    // при открытии форм (тариф мог смениться).
    _planForShopCache: null,

    async planForShop(shopID) {
        if (!shopID) return null;
        this._planForShopCache = this._planForShopCache || {};
        if (shopID in this._planForShopCache) return this._planForShopCache[shopID];
        const res = await API.get(`/api/shops/${shopID}/plan`);
        const plan = (res && res.ok && res.data && res.data.plan) ? res.data.plan : null;
        this._planForShopCache[shopID] = plan;
        return plan;
    },

    invalidatePlanCache() {
        this._planForShopCache = null;
    },

    // ============ АДМИН: /admin/plans ============

    async render() {
        const plans = await this.plans(true);
        const rows = plans.map(p => `
            <tr>
                <td data-label="Тариф"><strong>${esc(p.name)}</strong>${p.is_default ? ' <span style="color:var(--muted,#707070)">(по умолчанию)</span>' : ''}${p.pdn_lock ? ' 🔒ПДн' : ''}</td>
                <td data-label="Цена">${this.fmtMoney(p.price)}</td>
                <td data-label="Лимит">${this.fmtLimit(p.monthly_limit)}</td>
                <td data-label="Ключи">${this.fmtKeys(p.max_ai_keys)}</td>
                <td data-label="Инструменты" style="max-width:240px"><span style="display:block;overflow-wrap:anywhere;font-size:12px">${esc(this.toolsList(p))}</span></td>
                <td data-label="Порядок">${esc(p.sort_order)}</td>
                <td data-label="" style="white-space:nowrap">
                    <button class="btn btn--ghost btn--sm" onclick="Plans.editForm('${esc(p.id)}')">✏️ Ред.</button>
                    <button class="btn btn--danger btn--sm" onclick="Plans.remove('${esc(p.id)}')">🗑️</button>
                </td>
            </tr>`).join('');

        return `
            <div class="page-header">
                <div>
                    <h1>Тарифы</h1>
                    <p class="desc">Тарифная сетка приложения. Правки цены не перепевыставляют активные счета — новая цена попадает в счёт при следующем создании/смене тарифа.</p>
                </div>
                <button class="btn btn--primary" onclick="Plans.showForm()">+ Добавить тариф</button>
            </div>

            <div id="plan-form" style="display:none" class="card">
                <div class="card__title" id="plan-form-title">Новый тариф</div>
                <div id="plan-form-alert"></div>
                <input type="hidden" id="plan-id">
                <div class="form-group"><label>Название *</label><input type="text" id="plan-name" placeholder="Старт"></div>
                <div class="form-group"><label>Цена, ₽/мес (0 = billing отключён)</label><input type="number" id="plan-price" min="0" value="0"></div>
                <div class="form-group"><label>Лимит вызовов/мес (0 = безлимит)</label><input type="number" id="plan-limit" min="0" value="0"></div>
                <div class="form-group"><label>Лимит ИИ-ключей на магазин (0 = безлимит)</label><input type="number" id="plan-max-keys" min="0" value="0"></div>
                <div class="form-group"><label><input type="checkbox" id="plan-pdn-lock"> 🔒 Замок ПДн — защита персональных данных включена принудительно (тумблер магазина заблокирован; действует и на триале)</label></div>
                <div class="form-group">
                    <label><input type="checkbox" id="plan-tools-restrict" onchange="Plans._onRestrict(this.checked)"> Ограничить список инструментов</label>
                    <span class="form-check-hint">Галка в матрице = <strong>разрешение</strong> (белый список: отмечено — доступно агенту, не отмечено — скрыто). Выключенный лимитер = все инструменты. Группа «Служебные» (search_insales_tools, call_insales_tool, store_info) доступна на любом тарифе.</span>
                </div>
                <div id="plan-tools-block" style="display:none">
                    <div style="display:flex;gap:8px;margin:8px 0;flex-wrap:wrap">
                        <button type="button" class="btn btn--ghost btn--sm" onclick="Plans._preset('read')">Только чтение</button>
                        <button type="button" class="btn btn--ghost btn--sm" onclick="Plans._preset('classic')">Классика (чтение + товары/заказы/клиенты)</button>
                        <button type="button" class="btn btn--ghost btn--sm" onclick="Plans._preset('all')">Всё</button>
                    </div>
                    <div id="plan-tools-matrix"></div>
                    <div class="form-group"><label>Доп. токены (точные имена тулов или префиксы со *)</label>
                        <input type="text" id="plan-tools-extra" placeholder="update_seo, orders_custom*" oninput="Plans._syncToolCSV()">
                    </div>
                </div>
                <input type="hidden" id="plan-tools">
                <div class="form-group"><label>Порядок сортировки</label><input type="number" id="plan-sort" value="100"></div>
                <div class="form-group"><label><input type="checkbox" id="plan-default"> Тариф по умолчанию (для новых магазинов)</label></div>
                <div style="display:flex;gap:8px">
                    <button class="btn btn--primary" onclick="Plans.save()">💾 Сохранить</button>
                    <button class="btn btn--ghost" onclick="Plans.hideForm()">Отмена</button>
                </div>
            </div>

            <div class="card">
                <div class="table-wrap">
                <table class="table">
                    <thead><tr><th>Тариф</th><th>Цена</th><th>Лимит</th><th>Ключи</th><th>Инструменты</th><th>Порядок</th><th></th></tr></thead>
                    <tbody>${rows || '<tr><td colspan="7" class="empty">Тарифы не заданы</td></tr>'}</tbody>
                </table>
                </div>
            </div>

            <div class="card">
                <div class="card__title">Сброс триала</div>
                <p class="desc">Позволяет магазину пройти 7-дневный триал повторно. Работает только для неоплаченных магазинов (оплаченный период защищён).</p>
                <div class="form-group"><label>insales_id магазина</label><input type="text" id="trial-insales-id" placeholder="6237723"></div>
                <div id="trial-reset-alert"></div>
                <button class="btn btn--secondary" onclick="Plans.resetTrial()">Сбросить триал</button>
            </div>

            <div class="card">
                <div class="card__title">Расхождения цены</div>
                <p class="desc">Магазины, у которых сумма действующего счёта не совпадает с ценой назначенного тарифа (после правки тарифа).</p>
                <div id="stale-list"><em style="color:var(--muted,#707070)">Загрузка...</em></div>
            </div>`;
    },

    bind() {
        this.loadStale();
    },

    async loadStale() {
        const el = document.getElementById('stale-list');
        if (!el) return;
        const res = await API.get('/api/admin/billing/stale');
        if (!res || !res.ok) { el.innerHTML = '<em>Ошибка загрузки</em>'; return; }
        const rows = (res.data || []);
        // eslint-disable-next-line no-unsanitized/property -- esc() в шаблоне
        el.innerHTML = rows.length === 0
            ? '<em style="color:var(--muted,#707070)">Расхождений нет</em>'
            : `<div class="table-wrap"><table class="table">
                <thead><tr><th>Магазин</th><th>Тариф</th><th>Цена тарифа</th><th>Сумма счёта</th></tr></thead>
                <tbody>${rows.map(r => `<tr>
                    <td>${esc(r.shop_url)}</td><td>${esc(r.plan_name)}</td>
                    <td>${this.fmtMoney(r.plan_price)}</td><td>${this.fmtMoney(r.charge_price)}</td>
                </tr>`).join('')}</tbody></table></div>`;
    },

    showForm(id, p) {
        document.getElementById('plan-form-title').textContent = id ? 'Редактирование тарифа' : 'Новый тариф';
        document.getElementById('plan-id').value = id || '';
        document.getElementById('plan-name').value = p ? p.name : '';
        document.getElementById('plan-price').value = p ? p.price : 0;
        document.getElementById('plan-limit').value = p ? p.monthly_limit : 0;
        document.getElementById('plan-max-keys').value = p ? p.max_ai_keys : 0;
        document.getElementById('plan-pdn-lock').checked = p ? !!p.pdn_lock : false;
        document.getElementById('plan-sort').value = p ? p.sort_order : 100;
        document.getElementById('plan-default').checked = p ? !!p.is_default : false;
        document.getElementById('plan-form-alert').innerHTML = '';
        this._toolState = this._parseToolState(p ? p.allowed_tools : '');
        document.getElementById('plan-tools').value = p ? (p.allowed_tools || '') : '';
        document.getElementById('plan-tools-extra').value = this._toolState.extra.join(',');
        document.getElementById('plan-tools-restrict').checked = this._toolState.restrict;
        document.getElementById('plan-tools-block').style.display = this._toolState.restrict ? 'block' : 'none';
        this._toolMatrixHTML(this._toolState);
        document.getElementById('plan-form').style.display = 'block';
    },

    async editForm(id) {
        const plans = await this.plans(true);
        this.showForm(id, plans.find(p => p.id === id));
    },

    hideForm() {
        document.getElementById('plan-form').style.display = 'none';
    },

    async save() {
        const id = document.getElementById('plan-id').value;
        const body = App.readFields({
            name: ['plan-name', 'trim'],
            price: ['plan-price', 'int'],
            monthly_limit: ['plan-limit', 'int'],
            max_ai_keys: ['plan-max-keys', 'int'],
            sort_order: ['plan-sort', 'int'],
            is_default: ['plan-default', 'bool'],
            pdn_lock: ['plan-pdn-lock', 'bool'],
        });
        // allowed_tools собирается из матрицы + доп. токенов; снимаем ограничение → '' (все).
        body.allowed_tools = this._toolState && this._toolState.restrict
            ? this._csvFromToolState(this._toolState, this._extraTokens())
            : '';
        const res = id
            ? await API.put('/api/admin/plans/' + id, body)
            : await API.post('/api/admin/plans', body);
        if (res && res.ok) {
            this._plansCache = null;
            App.navigate('/admin/plans');
        } else {
            document.getElementById('plan-form-alert').innerHTML =
                '<div class="alert alert--error">' + esc(res ? res.data.error : 'Ошибка') + '</div>';
        }
    },

    async remove(id) {
        if (!confirm('Удалить тариф?')) return;
        const res = await API.del('/api/admin/plans/' + id);
        if (!res || !res.ok) {
            alert(res ? res.data.error : 'Ошибка');
            return;
        }
        this._plansCache = null;
        App.navigate('/admin/plans');
    },

    async resetTrial() {
        const insalesID = document.getElementById('trial-insales-id').value.trim();
        const el = document.getElementById('trial-reset-alert');
        if (!insalesID) { el.innerHTML = '<div class="alert alert--error">Укажите insales_id</div>'; return; }
        const res = await API.post('/api/admin/trials/reset', { insales_id: insalesID });
        // eslint-disable-next-line no-unsanitized/property -- esc() в шаблоне
        el.innerHTML = res && res.ok
            ? '<div class="alert alert--success">Триал сброшен. Новый триал-счёт создастся при следующем входе магазина.</div>'
            : '<div class="alert alert--error">' + esc(res ? res.data.error : 'Ошибка') + '</div>';
    },

    // ============ МОДАЛКА ТАРИФА МАГАЗИНА (shops.js) ============

    async showShopModal(shopID) {
        const modal = document.getElementById('plan-modal');
        const result = document.getElementById('plan-modal-result');
        modal.style.display = 'block';
        result.innerHTML = '<div class="alert alert--info">Загрузка тарифа...</div>';

        const [infoRes, plans, keysRes] = await Promise.all([
            API.get(`/api/shops/${shopID}/plan`),
            this.plans(false),
            API.get('/api/ai-keys?per_page=100'),
        ]);
        if (!infoRes || !infoRes.ok) {
            result.innerHTML = '<div class="alert alert--error">' + esc(infoRes ? infoRes.data.error : 'Ошибка') + '</div>';
            return;
        }
        const d = infoRes.data;
        const plan = d.plan || {};
        const next = d.next_plan;
        const limit = Number(plan.monthly_limit || 0);
        const used = Number(d.used || 0);
        const pct = limit > 0 ? Math.min(100, Math.round(used / limit * 100)) : 0;
        const overageState = !limit ? '' : d.overage_used
            ? (d.clean_months >= 1 ? 'доступна' : `заблокирована до ${esc(d.overage_used.slice(0, 7))}`) // usage месяц
            : 'доступна';
        const keysUsed = keysRes && keysRes.ok
            ? (keysRes.data.items || []).filter(k => k.shop_id === shopID).length
            : null;

        const options = plans
            .filter(p => Number(p.price) > 0)
            .map(p => `<option value="${esc(p.id)}" ${plan.id === p.id ? 'selected' : ''}>${esc(p.name)} — ${this.fmtMoney(p.price)} (${this.fmtLimit(p.monthly_limit)})</option>`)
            .join('');

        const confURL = this._confURL(shopID);
        // eslint-disable-next-line no-unsanitized/property -- esc() в шаблоне
        result.innerHTML = `
            <div class="alert alert--${d.billing && d.billing.status === 'active' ? 'success' : 'error'}">
                Подписка: ${d.billing && d.billing.status === 'active' ? 'активна' : 'не оплачена'}
                ${d.billing && d.billing.until ? '· до ' + esc(String(d.billing.until).slice(0, 10)) : ''}
                ${d.trial_used && d.trial_until ? '<br><small>Триал использован до ' + esc(String(d.trial_until).slice(0, 10)) + '</small>' : ''}
            </div>
            ${limit ? `<p><strong>Вызовы за ${esc(d.month)}:</strong> ${used.toLocaleString('ru-RU')} / ${limit.toLocaleString('ru-RU')} (${pct}%)${limit ? ' · переполоса +20%: ' + overageState : ''}</p>
            <div style="background:var(--border,#eee);height:8px;border-radius:4px;overflow:hidden;margin:8px 0">
                <div style="width:${pct}%;height:100%;background:${pct >= 100 ? 'var(--danger,#e74c3c)' : 'var(--success,#27ae60)'}"></div>
            </div>` : `<p><strong>Текущий тариф:</strong> ${esc(plan.name)} — безлимит.</p>`}
            <p><strong>ИИ-ключи:</strong> ${keysUsed === null ? '—' : keysUsed + ' из ' + this.fmtKeys(plan.max_ai_keys)}${plan.pdn_lock ? ' · 🔒 Защита ПДн включена тарифом' : ''}</p>
            ${next ? `<div class="alert alert--info">С ${esc(String(next.applies_at || d.billing && d.billing.until || '').slice(0, 10))} вступит тариф «${esc(next.name)}».</div>` : ''}
            ${confURL ? `<div class="alert alert--warning">Счёт ожидает подтверждения — <a href="${esc(confURL)}" target="_blank" rel="noopener">перейдите к оплате в личном кабинете InSales</a>.</div>` : ''}
            <div class="form-group">
                <label>Сменить тариф (цена — со следующего платежа, лимиты/функции — вместе с ней)</label>
                <select id="plan-select" style="width:100%">${options}</select>
            </div>
            <div id="plan-switch-alert"></div>
            <button class="btn btn--primary" onclick="Plans.switchPlan('${esc(shopID)}')">Сменить тариф</button>`;

        modal.dataset.planId = shopID;
    },

    // confirmation_url предыдущего переключения (SPA помнит между открытиями модалки)
    _confURL(shopID) {
        this._conf = this._conf || {};
        return this._conf[shopID] || '';
    },

    async switchPlan(shopID) {
        const planID = document.getElementById('plan-select').value;
        const el = document.getElementById('plan-switch-alert');
        el.innerHTML = '<div class="alert alert--info">Меняем тариф в InSales...</div>';
        const res = await API.post(`/api/shops/${shopID}/plan`, { plan_id: planID });
        if (res && res.ok) {
            if (res.data.confirmation_url) {
                this._conf = this._conf || {};
                this._conf[shopID] = res.data.confirmation_url;
            }
            // eslint-disable-next-line no-unsanitized/property -- esc() в шаблоне
            el.innerHTML = `<div class="alert alert--success">${esc(res.data.note)}
                ${res.data.confirmation_url ? ` <a href="${esc(res.data.confirmation_url)}" target="_blank" rel="noopener">Подтвердить счёт в InSales →</a>` : ''}</div>`;
        } else {
            el.innerHTML = '<div class="alert alert--error">' + esc(res ? res.data.error : 'Ошибка') + '</div>';
        }
    },

    closeShopModal() {
        document.getElementById('plan-modal').style.display = 'none';
    },
};
