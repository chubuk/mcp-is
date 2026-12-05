    const output = document.getElementById('output');
    const summary = document.getElementById('summary');
    let passed = 0, failed = 0;

    function log(msg, ok) {
        const div = document.createElement('div');
        div.className = 'test ' + (ok ? 'pass' : 'fail');
        div.textContent = (ok ? 'PASS' : 'FAIL') + ': ' + msg;
        output.appendChild(div);
        ok ? passed++ : failed++;
    }

    function assert(condition, msg) {
        log(msg, !!condition);
    }

    // === localStorage tests ===
    localStorage.clear();

    assert(localStorage.getItem('token') === null, 'localStorage starts empty');

    localStorage.setItem('token', 'test-jwt-token');
    assert(localStorage.getItem('token') === 'test-jwt-token', 'localStorage stores token');

    localStorage.removeItem('token');
    assert(localStorage.getItem('token') === null, 'localStorage removes token');

    // === API object tests ===
    assert(typeof API !== 'undefined', 'API object exists');
    assert(typeof API.request === 'function', 'API.request is function');
    assert(typeof API.get === 'function', 'API.get is function');
    assert(typeof API.post === 'function', 'API.post is function');
    assert(typeof API.put === 'function', 'API.put is function');
    assert(typeof API.del === 'function', 'API.del is function');
    assert(typeof API.setToken === 'function', 'API.setToken is function');
    assert(typeof API.clearToken === 'function', 'API.clearToken is function');
    assert(typeof API.isLoggedIn === 'function', 'API.isLoggedIn is function');

    // Fake JWT with future expiry for isLoggedIn test
    const fakePayload = btoa(JSON.stringify({ user_id: 1, exp: Math.floor(Date.now() / 1000) + 3600 }));
    const fakeJwt = 'eyJhbGciOiJIUzI1NiJ9.' + fakePayload + '.sig';

    API.setToken(fakeJwt);
    assert(API.token === fakeJwt, 'API.setToken sets token');
    assert(API.isLoggedIn() === true, 'API.isLoggedIn returns true with valid JWT');

    API.clearToken();
    assert(API.token === null, 'API.clearToken clears token');
    assert(API.isLoggedIn() === false, 'API.isLoggedIn returns false when no token');

    localStorage.setItem('impersonating', 'true');
    localStorage.setItem('admin_token', 'x');
    API.clearSession();
    assert(localStorage.getItem('impersonating') === null, 'clearSession removes impersonating flag');
    assert(localStorage.getItem('admin_token') === null, 'clearSession removes admin_token');
    assert(API.token === null, 'clearSession keeps token empty');

    // === Auth object tests ===
    assert(typeof Auth !== 'undefined', 'Auth object exists');
    assert(typeof Auth.renderLogin === 'function', 'Auth.renderLogin is function');
    assert(typeof Auth.renderRegister === 'function', 'Auth.renderRegister is function');

    const loginHTML = Auth.renderLogin();
    assert(loginHTML.includes('login-form'), 'renderLogin contains login form');
    assert(loginHTML.includes('Войти'), 'renderLogin contains submit button');

    const regHTML = Auth.renderRegister();
    assert(regHTML.includes('register-form'), 'renderRegister contains register form');
    assert(regHTML.includes('Зарегистрироваться'), 'renderRegister contains submit button');
    assert(regHTML.includes('reg-nickname'), 'renderRegister has nickname field');

    // === App object tests ===
    assert(typeof App !== 'undefined', 'App object exists');
    assert(typeof App.navigate === 'function', 'App.navigate is function');
    assert(typeof App.routes === 'object', 'App.routes is object');
    assert(App.routes.some(r => r.path === '/login'), 'App.routes has /login');
    assert(App.routes.some(r => r.path === '/register'), 'App.routes has /register');
    assert(App.routes.some(r => r.path === '/dashboard'), 'App.routes has /dashboard');
    assert(App.routes.some(r => r.path === '/shops'), 'App.routes has /shops');
    assert(App.routes.some(r => r.path === '/ai-keys'), 'App.routes has /ai-keys');
    assert(App.routes.some(r => r.path === '/settings'), 'App.routes has /settings');

    // === Dashboard object tests ===
    assert(typeof Dashboard !== 'undefined', 'Dashboard object exists');
    assert(typeof Dashboard.render === 'function', 'Dashboard.render is function');

    // === Shops object tests ===
    assert(typeof Shops !== 'undefined', 'Shops object exists');
    assert(typeof Shops.render === 'function', 'Shops.render is function');
    assert(typeof Shops.showForm === 'function', 'Shops.showForm is function');
    assert(typeof Shops.hideForm === 'function', 'Shops.hideForm is function');

    const parsedLabeled = Shops.parseInsalesData('Название: Test\nДомен: https://myshop-dgi816.myinsales.ru/admin\nID ключа: mcpis\nПароль: secret123');
    assert(parsedLabeled && parsedLabeled.api_key_id === 'mcpis', 'parseInsalesData labeled: api_key_id');
    assert(parsedLabeled && parsedLabeled.api_password === 'secret123', 'parseInsalesData labeled: api_password');
    assert(parsedLabeled && parsedLabeled.shop_url === 'myshop-dgi816.myinsales.ru', 'parseInsalesData labeled: domain без схемы и пути');
    assert(parsedLabeled && parsedLabeled.name === 'Test', 'parseInsalesData labeled: name');
    const parsedInSales = Shops.parseInsalesData('MyKey\nИдентификатор\nc06a4060\nПароль\n802a7fc1\nПример URL\nhttps://c06a:802a@shop.myinsales.ru/admin/products.json');
    assert(parsedInSales && parsedInSales.api_key_id === 'c06a4060' && parsedInSales.shop_url === 'shop.myinsales.ru', 'parseInsalesData InSales-формат работает');

    // === AIKeys object tests ===
    assert(typeof AIKeys !== 'undefined', 'AIKeys object exists');
    assert(typeof AIKeys.render === 'function', 'AIKeys.render is function');
    assert(typeof AIKeys.bind === 'function', 'AIKeys.bind is function');
    assert(typeof AIKeys.showForm === 'function', 'AIKeys.showForm is function');

    // === Responsive navigation tests ===
    assert(typeof App.toggleNav === 'function', 'App.toggleNav is function');
    assert(typeof App.closeNav === 'function', 'App.closeNav is function');

    // === Admin object tests ===
    assert(typeof Admin !== 'undefined', 'Admin object exists');
    assert(typeof Admin.renderUsers === 'function', 'Admin.renderUsers is function');
    assert(typeof Admin.renderStats === 'function', 'Admin.renderStats is function');

    // === CSS responsive classes ===
    const styleSheet = document.styleSheets[0];
    let hasTableWrap = false;
    let hasStatsGrid = false;
    let hasMediaQuery = false;
    let hasHeaderToggle = false;
    try {
        for (const rule of styleSheet.cssRules) {
            if (rule.selectorText === '.table-wrap') hasTableWrap = true;
            if (rule.selectorText === '.stats-grid') hasStatsGrid = true;
            if (rule.selectorText === '.header__toggle') hasHeaderToggle = true;
            if (rule.type === CSSRule.MEDIA_RULE) hasMediaQuery = true;
        }
    } catch(e) {}
    assert(hasTableWrap, 'CSS has .table-wrap class');
    assert(hasStatsGrid, 'CSS has .stats-grid class');
    assert(hasHeaderToggle, 'CSS has .header__toggle class');
    assert(hasMediaQuery, 'CSS has @media queries');

    // === esc() tests ===
    const AMP = String.fromCharCode(38);
    assert(typeof esc === 'function', 'esc is function');
    assert(esc('<b>x</b>') === AMP + 'lt;b' + AMP + 'gt;x' + AMP + 'lt;/b' + AMP + 'gt;', 'esc escapes angle brackets');
    assert(esc(AMP) === AMP + 'amp;', 'esc escapes ampersand');
    assert(esc('"q"') === AMP + 'quot;q' + AMP + 'quot;', 'esc escapes double quotes');
    assert(esc("'s'") === AMP + '#39;s' + AMP + '#39;', 'esc escapes single quotes');
    assert(esc(null) === '', 'esc(null) returns empty string');
    assert(esc(undefined) === '', 'esc(undefined) returns empty string');
    assert(esc(42) === '42', 'esc passes numbers unchanged');
    assert(esc('plain') === 'plain', 'esc passes safe strings unchanged');

    // === Summary ===
    const total = passed + failed;
    summary.textContent = total + ' tests: ' + passed + ' passed, ' + failed + ' failed';
    summary.style.color = failed === 0 ? '#27ae60' : '#e74c3c';
