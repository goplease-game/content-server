// Component registry
window.dashboardComponents = {
    'home': null,
    'page-edits': null,
    'log': null,
    'change-requests': null,
    'feedback': null,
    'posts': null
};

window.formatDate = function (dateString) {
    const date = new Date(dateString);
    return date.toLocaleDateString('en-US', {
        hour12: false,
        year: 'numeric',
        month: 'short',
        day: 'numeric',
        hour: '2-digit',
        minute: '2-digit'
    });
};

function dashboardApp() {
    return {
        loadingTemplate: false,
        templateError: null,
        currentRoute: 'home',
        currentTitle: 'Dashboard',
        templateContent: '',
        templateCache: {},
        componentCache: {},
        // Desktop only: the sidebar is pinned open there unless collapsed.
        sidebarCollapsed: localStorage.getItem('dashboard.sidebarCollapsed') === '1',
        // Width animation is off until the first paint, so a saved collapsed state doesn't animate in.
        sidebarAnimate: false,

        // On wide screens the drawer is pinned (lg:drawer-open) and its checkbox
        // does nothing, so the button collapses it; on narrow ones it opens the overlay.
        toggleSidebar() {
            if (window.matchMedia('(min-width: 64rem)').matches) {
                this.sidebarCollapsed = !this.sidebarCollapsed;
                localStorage.setItem('dashboard.sidebarCollapsed', this.sidebarCollapsed ? '1' : '0');
                this.$refs.drawerToggle.checked = false;
            } else {
                this.$refs.drawerToggle.checked = !this.$refs.drawerToggle.checked;
            }
        },

        async init() {
            requestAnimationFrame(() => requestAnimationFrame(() => { this.sidebarAnimate = true; }));

            // Handle browser back/forward buttons
            window.addEventListener('popstate', (e) => {
                if (e.state && e.state.route) {
                    this.currentRoute = e.state.route;
                    this.currentTitle = e.state.title;
                    this.loadTemplate();
                }
            });

            // Load initial route from hash
            const hash = window.location.hash.slice(1);
            if (hash && window.dashboardComponents.hasOwnProperty(hash)) {
                await this.navigate(hash, false);
            } else {
                // Load home by default
                await this.navigate('home', false);
            }
        },

        async navigate(route, pushState = true) {
            this.currentRoute = route;
            this.currentTitle = this.getTitleForRoute(route);
            this.templateError = null;

            if (pushState) {
                const url = `/dashboard/#${route}`;
                window.history.pushState({ route, title: this.currentTitle }, '', url);
            }

            await this.loadTemplate();
        },

        async loadTemplate() {
            // Check cache first
            if (this.templateCache[this.currentRoute]) {
                this.setContent(this.templateCache[this.currentRoute]);
                return;
            }

            this.loadingTemplate = true;
            this.templateError = null;

            try {
                // Load component JS first
                await this.loadComponentScript(this.currentRoute);

                // Then load HTML template
                const response = await fetch(`/assets/dashboard/${this.currentRoute}.html`);

                if (!response.ok) {
                    throw new Error(`Failed to load template: ${response.status}`);
                }

                const html = await response.text();

                // Cache the template and component
                this.templateCache[this.currentRoute] = html;
                this.componentCache[this.currentRoute] = window.dashboardComponents[this.currentRoute];
                this.setContent(html);

            } catch (error) {
                console.error('Error loading template:', error);
                this.templateError = 'Failed to load page template. Please try again.';
            } finally {
                this.loadingTemplate = false;
            }
        },

        // setContent shows the page's html. It is set on the element, not
        // bound with x-html: x-html would start the page's components inside
        // its own effect, so a change to their state, such as typing into an
        // x-model field, would render the whole page again and reset it.
        // Alpine starts the new elements itself, and stops the old ones.
        setContent(html) {
            this.templateContent = html;
            this.$refs.content.innerHTML = html;
        },

        async loadComponentScript(route) {
            // Check if component is already loaded
            if (window.dashboardComponents[route]) {
                return;
            }

            return new Promise((resolve, reject) => {
                const script = document.createElement('script');
                script.src = `/assets/dashboard/${route}.js`;
                script.onload = () => resolve();
                script.onerror = () => reject(new Error(`Failed to load component: ${route}`));
                document.head.appendChild(script);
            });
        },

        // Helper function
        formatDate(dateString) {
            const date = new Date(dateString);
            return date.toLocaleDateString('en-US', {
                hour12: false,
                year: 'numeric',
                month: 'short',
                day: 'numeric',
                hour: '2-digit',
                minute: '2-digit'
            });
        },

        getTitleForRoute(route) {
            const titles = {
                'home': 'Dashboard',
                'change-requests': 'Change requests',
                'feedback': 'Feedback',
                'posts': 'Posts',
            };
            return titles[route] || 'Dashboard';
        }
    }
}