class EasyTracker {
    constructor() {
        this.currentProject = null;
        this.isLocalMode = false;
        this.hasUnsavedChanges = false;
        this.autosaveTimer = null;
        this.requirementsTimer = null;
        this.architectureTimer = null;
        this.eventSource = null;
        
        this.initializeElements();
        this.initializeEventListeners();
        this.init();
    }

    async init() {
        // Auth gate: if auth is enabled and we are not authenticated,
        // show the login screen and do not initialize the app.
        try {
            const authInfo = await fetch('/api/auth/info').then(r => r.ok ? r.json() : null);
            if (authInfo && authInfo.enabled) {
                const probe = await fetch('/api/info');
                if (probe.status === 401) {
                    this.showLoginScreen(authInfo);
                    return;
                }
            }
        } catch (error) {
            console.error('Auth check failed:', error);
        }

        this.loadAppInfo();
        this.loadProjects();
        this.checkClaudeStatus();
    }

    showLoginScreen(authInfo) {
        const loginUrl = (authInfo && authInfo.google_login_url) || '/api/auth/google/login';
        const overlay = document.createElement('div');
        overlay.id = 'loginOverlay';
        overlay.style.cssText = 'position:fixed;inset:0;z-index:9999;display:flex;align-items:center;' +
            'justify-content:center;background:var(--bg-base,#0f1117);';
        overlay.innerHTML =
            '<div style="text-align:center;max-width:360px;padding:40px;">' +
            '<h1 style="color:var(--text-primary,#e8eaf0);font-size:28px;margin:0 0 8px;">EasyTracker</h1>' +
            '<p style="color:var(--text-muted,#6b7280);margin:0 0 28px;">Войдите, чтобы продолжить</p>' +
            '<button id="googleLoginBtn" style="cursor:pointer;width:100%;padding:12px 20px;font-size:15px;' +
            'border:1px solid var(--border,#2e3248);border-radius:8px;background:var(--bg-elevated,#252836);' +
            'color:var(--text-primary,#e8eaf0);display:flex;align-items:center;justify-content:center;gap:10px;">' +
            '<svg width="18" height="18" viewBox="0 0 48 48"><path fill="#EA4335" d="M24 9.5c3.54 0 6.71 1.22 9.21 3.6l6.85-6.85C35.9 2.38 30.47 0 24 0 14.62 0 6.51 5.38 2.56 13.22l7.98 6.19C12.43 13.72 17.74 9.5 24 9.5z"/><path fill="#4285F4" d="M46.98 24.55c0-1.57-.15-3.09-.38-4.55H24v9.02h12.94c-.58 2.96-2.26 5.48-4.78 7.18l7.73 6c4.51-4.18 7.09-10.36 7.09-17.65z"/><path fill="#FBBC05" d="M10.53 28.59c-.48-1.45-.76-2.99-.76-4.59s.27-3.14.76-4.59l-7.98-6.19C.92 16.46 0 20.12 0 24c0 3.88.92 7.54 2.56 10.78l7.97-6.19z"/><path fill="#34A853" d="M24 48c6.48 0 11.93-2.13 15.89-5.81l-7.73-6c-2.15 1.45-4.92 2.3-8.16 2.3-6.26 0-11.57-4.22-13.47-9.91l-7.98 6.19C6.51 42.62 14.62 48 24 48z"/></svg>' +
            'Войти через Google</button></div>';
        document.body.appendChild(overlay);
        document.getElementById('googleLoginBtn').addEventListener('click', () => {
            window.location.href = loginUrl;
        });
    }

    initializeElements() {
        // Header elements
        this.newProjectBtn = document.getElementById('newProjectBtn');
        this.searchInput = document.getElementById('searchInput');
        this.themeToggle = document.getElementById('themeToggle');
        this.modeIndicator = document.getElementById('modeIndicator');
        
        // Sidebar elements
        this.projectsList = document.getElementById('projectsList');
        
        // Editor elements
        this.editorSection = document.getElementById('editorSection');
        this.welcomeSection = document.getElementById('welcomeSection');
        this.searchResults = document.getElementById('searchResults');
        this.editor = document.getElementById('editor');
        this.preview = document.getElementById('preview');
        this.saveBtn = document.getElementById('saveBtn');
        this.todayBtn = document.getElementById('todayBtn');
        this.conflictBanner = document.getElementById('conflictBanner');
        this.reloadBtn = document.getElementById('reloadBtn');
        this.saveMyChangesBtn = document.getElementById('saveMyChangesBtn');
        
        // Modal elements
        this.createProjectModal = document.getElementById('createProjectModal');
        this.projectNameInput = document.getElementById('projectName');
        this.confirmCreateBtn = document.getElementById('confirmCreateBtn');
        this.cancelCreateBtn = document.getElementById('cancelCreateBtn');
        this.closeModalBtn = document.getElementById('closeModalBtn');
        
        // Search elements
        this.searchContent = document.getElementById('searchContent');
        this.closeSearchBtn = document.getElementById('closeSearchBtn');
        
        // Requirements elements
        this.requirementsEditor = document.getElementById('requirementsEditor');
        this.requirementsPreview = document.getElementById('requirementsPreview');
        this.architectureEditor = document.getElementById('architectureEditor');
        this.architecturePreview = document.getElementById('architecturePreview');
        this.saveArchitectureBtn = document.getElementById('saveArchitectureBtn');
        this.saveRequirementsBtn = document.getElementById('saveRequirementsBtn');
        
        // AI elements
        this.aiRequirementsBtn = document.getElementById('aiRequirementsBtn');
        this.aiTasksBtn = document.getElementById('aiTasksBtn');
        this.requirementsAiMessages = document.getElementById('requirementsAiMessages');
        this.requirementsAiInput = document.getElementById('requirementsAiInput');
        this.sendRequirementsAiBtn = document.getElementById('sendRequirementsAiBtn');
        this.clearRequirementsAiBtn = document.getElementById('clearRequirementsAiBtn');
        this.tasksAiMessages = document.getElementById('tasksAiMessages');
        this.tasksAiInput = document.getElementById('tasksAiInput');
        this.sendTasksAiBtn = document.getElementById('sendTasksAiBtn');
        this.clearTasksAiBtn = document.getElementById('clearTasksAiBtn');
        
        // Tasks view elements
        this.dateFilter = document.getElementById('dateFilter');
        this.applyDateFilter = document.getElementById('applyDateFilter');
        this.clearDateFilter = document.getElementById('clearDateFilter');
        this.groupByStatus = document.getElementById('groupByStatus');
        this.tasksContent = document.getElementById('tasksContent');
        
        // Section and tab elements
        this.sectionBtns = document.querySelectorAll('.section-btn');
        this.tabBtns = document.querySelectorAll('.tab-btn');
    }

    initializeEventListeners() {
        // Header events
        this.newProjectBtn.addEventListener('click', () => this.showCreateProjectModal());
        this.searchInput.addEventListener('input', (e) => this.handleSearch(e.target.value));
        this.searchInput.addEventListener('keydown', (e) => {
            if (e.key === 'Escape') {
                this.clearSearch();
            }
        });
        this.themeToggle.addEventListener('click', () => this.toggleTheme());
        
        // Editor events
        this.editor.addEventListener('input', () => this.handleEditorChange());
        this.saveBtn.addEventListener('click', () => this.saveAndNumber());
        document.getElementById('ticketsBtn').addEventListener('click', () => this.assignTickets());
        this.todayBtn.addEventListener('click', () => this.insertTodayHeader());
        this.reloadBtn.addEventListener('click', () => this.reloadCurrentProject());
        this.saveMyChangesBtn.addEventListener('click', () => this.saveCurrentProject(true));
        window.addEventListener('focus', () => this.syncFromServer());
        
        // Requirements events
        this.requirementsEditor.addEventListener('input', () => this.handleRequirementsChange());
        this.saveRequirementsBtn.addEventListener('click', () => this.saveRequirements());
        this.architectureEditor.addEventListener('input', () => this.handleArchitectureChange());
        this.saveArchitectureBtn.addEventListener('click', () => this.saveArchitecture());

        // AI events
        this.aiRequirementsBtn.addEventListener('click', () => this.switchTab('requirements-ai'));
        this.aiTasksBtn.addEventListener('click', () => this.switchTab('tasks-ai'));
        this.sendRequirementsAiBtn.addEventListener('click', () => this.sendAiMessage('requirements'));
        this.clearRequirementsAiBtn.addEventListener('click', () => this.clearAiChat('requirements'));
        this.sendTasksAiBtn.addEventListener('click', () => this.sendAiMessage('tasks'));
        this.clearTasksAiBtn.addEventListener('click', () => this.clearAiChat('tasks'));
        
        // AI input enter key
        this.requirementsAiInput.addEventListener('keydown', (e) => {
            if (e.key === 'Enter' && !e.shiftKey) {
                e.preventDefault();
                this.sendAiMessage('requirements');
            }
        });
        this.tasksAiInput.addEventListener('keydown', (e) => {
            if (e.key === 'Enter' && !e.shiftKey) {
                e.preventDefault();
                this.sendAiMessage('tasks');
            }
        });
        
        // Modal events
        this.confirmCreateBtn.addEventListener('click', () => this.createProject());
        this.cancelCreateBtn.addEventListener('click', () => this.hideCreateProjectModal());
        this.closeModalBtn.addEventListener('click', () => this.hideCreateProjectModal());
        this.projectNameInput.addEventListener('keydown', (e) => {
            if (e.key === 'Enter') {
                this.createProject();
            } else if (e.key === 'Escape') {
                this.hideCreateProjectModal();
            }
        });
        
        // Search events
        this.closeSearchBtn.addEventListener('click', () => this.clearSearch());
        
        // Tasks view events
        this.applyDateFilter.addEventListener('click', () => this.loadTasksView());
        this.clearDateFilter.addEventListener('click', () => {
            this.dateFilter.value = '';
            this.loadTasksView();
        });
        this.groupByStatus.addEventListener('change', () => this.loadTasksView());
        // Calendar scheduler: open the inline form when a task's 📅 is clicked
        this.tasksContent.addEventListener('click', (e) => {
            const btn = e.target.closest('.task-cal-btn');
            if (btn) this.openScheduler(btn);
        });
        this.dateFilter.addEventListener('keydown', (e) => {
            if (e.key === 'Enter') {
                this.loadTasksView();
            }
        });
        
        // Section events
        this.sectionBtns.forEach(btn => {
            btn.addEventListener('click', (e) => this.switchSection(e.target.dataset.section));
        });
        
        // Tab events
        this.tabBtns.forEach(btn => {
            btn.addEventListener('click', (e) => this.switchTab(e.target.dataset.tab));
        });
        
        // Keyboard shortcuts
        document.addEventListener('keydown', (e) => this.handleKeyboard(e));
        
        // Handle modal overlay clicks
        this.createProjectModal.addEventListener('click', (e) => {
            if (e.target === this.createProjectModal) {
                this.hideCreateProjectModal();
            }
        });
    }

    async loadAppInfo() {
        try {
            const response = await fetch('/api/info');
            const info = await response.json();
            
            if (info.version) {
                document.getElementById('appVersion').textContent = `v${info.version}`;
            }
            
            this.isLocalMode = info.mode === 'local';
            
            if (this.isLocalMode) {
                this.modeIndicator.textContent = `📁 ${this.shortenPath(info.local_dir)}`;
                this.modeIndicator.style.display = 'block';
                this.initializeWatcher();
            }
        } catch (error) {
            console.error('Failed to load app info:', error);
        }
    }

    shortenPath(path) {
        if (path.length <= 30) return path;
        const home = path.replace(/^\/Users\/[^\/]+/, '~');
        if (home.length <= 30) return home;
        
        const parts = home.split('/');
        if (parts.length > 3) {
            return parts[0] + '/.../' + parts.slice(-2).join('/');
        }
        
        return home;
    }

    initializeWatcher() {
        if (!this.isLocalMode) return;
        
        this.eventSource = new EventSource('/api/watch');
        
        this.eventSource.addEventListener('file-changed', (e) => {
            const data = JSON.parse(e.data);
            this.handleFileChange(data);
        });
        
        this.eventSource.addEventListener('error', (e) => {
            console.error('SSE error:', e);
        });
    }

    handleFileChange(data) {
        const { project_id, op } = data;
        
        if (op === 'delete' || op === 'create') {
            // Refresh project list
            this.loadProjects();
        }
        
        if (this.currentProject && this.currentProject.id === project_id) {
            if (this.hasUnsavedChanges) {
                this.showConflictBanner();
            } else {
                this.reloadCurrentProject();
            }
        }
    }

    showConflictBanner() {
        this.conflictBanner.style.display = 'block';
    }

    hideConflictBanner() {
        this.conflictBanner.style.display = 'none';
    }

    async loadProjects() {
        try {
            const response = await fetch('/api/projects');
            const projects = await response.json();
            
            this.renderProjectsList(projects);
        } catch (error) {
            console.error('Failed to load projects:', error);
        }
    }

    renderProjectsList(projects) {
        this.projectsList.innerHTML = '';
        
        if (projects.length === 0) {
            const emptyItem = document.createElement('li');
            emptyItem.className = 'project-item';
            emptyItem.innerHTML = '<div class="project-name" style="color: var(--text-muted);">No projects yet</div>';
            this.projectsList.appendChild(emptyItem);
            return;
        }
        
        projects.forEach(project => {
            const item = document.createElement('li');
            item.className = 'project-item';
            item.dataset.projectId = project.id;
            
            const updatedAt = new Date(project.updated_at).toLocaleDateString();
            const size = this.formatFileSize(project.size);
            
            item.innerHTML = `
                <div class="project-info">
                    <div class="project-name">${this.escapeHtml(project.name)}</div>
                    <div class="project-meta">${updatedAt} • ${size}</div>
                </div>
                <div class="project-actions">
                    <button class="delete-project-btn" title="Delete project" data-project-id="${project.id}">🗑</button>
                </div>
            `;
            
            // Обработчик клика на проект (кроме кнопки удаления)
            item.addEventListener('click', (e) => {
                if (!e.target.classList.contains('delete-project-btn')) {
                    this.loadProject(project);
                }
            });
            
            // Обработчик удаления проекта
            const deleteBtn = item.querySelector('.delete-project-btn');
            deleteBtn.addEventListener('click', (e) => {
                e.stopPropagation();
                this.deleteProject(project);
            });
            
            if (this.currentProject && this.currentProject.id === project.id) {
                item.classList.add('active');
            }
            
            this.projectsList.appendChild(item);
        });
    }

    formatFileSize(bytes) {
        if (bytes === 0) return '0 B';
        const k = 1024;
        const sizes = ['B', 'KB', 'MB'];
        const i = Math.floor(Math.log(bytes) / Math.log(k));
        return parseFloat((bytes / Math.pow(k, i)).toFixed(1)) + ' ' + sizes[i];
    }

    escapeHtml(text) {
        const div = document.createElement('div');
        div.textContent = text;
        return div.innerHTML;
    }

    // Render a small subset of inline Markdown (bold, inline code) safely:
    // escape first, then apply formatting so raw ** and ` are not shown literally.
    inlineMarkdown(text) {
        let html = this.escapeHtml(text);
        html = html.replace(/`([^`]+)`/g, '<code>$1</code>');
        html = html.replace(/\*\*([^*]+)\*\*/g, '<strong>$1</strong>');
        return html;
    }

    async loadProject(project) {
        if (this.hasUnsavedChanges) {
            if (!confirm('You have unsaved changes. Load another project?')) {
                return;
            }
        }
        
        try {
            const response = await fetch(`/api/projects/${project.id}`);
            if (!response.ok) {
                throw new Error('Failed to load project');
            }
            
            const content = await response.text();
            
            this.currentProject = project;
            this.editor.value = content;
            this.setBase(content, response);
            this.hasUnsavedChanges = false;
            this.hideConflictBanner();
            
            this.showEditor();
            this.updatePreview();
            this.switchSection('tasks');
            this.renderProjectsList(await this.fetchProjects());
            
        } catch (error) {
            console.error('Failed to load project:', error);
            alert('Failed to load project');
        }
    }

    async fetchProjects() {
        const response = await fetch('/api/projects');
        return await response.json();
    }

    showEditor() {
        this.editorSection.style.display = 'flex';
        this.welcomeSection.style.display = 'none';
        this.searchResults.style.display = 'none';
    }

    showWelcome() {
        this.editorSection.style.display = 'none';
        this.welcomeSection.style.display = 'flex';
        this.searchResults.style.display = 'none';
    }

    showSearch() {
        this.editorSection.style.display = 'none';
        this.welcomeSection.style.display = 'none';
        this.searchResults.style.display = 'flex';
    }

    handleEditorChange() {
        this.hasUnsavedChanges = true;
        this.scheduleAutosave();
    }

    scheduleAutosave() {
        if (this.autosaveTimer) {
            clearTimeout(this.autosaveTimer);
        }
        
        this.autosaveTimer = setTimeout(() => {
            this.saveCurrentProject();
        }, 1500);
    }

    // Remember which version of the file the editor content is based on
    setBase(content, response) {
        this.baseContent = content;
        this.baseRevision = response.headers.get('X-Revision') || '';
    }

    // Pick up changes made outside this tab (e.g. by the Telegram bot)
    async syncFromServer() {
        const project = this.currentProject;
        const untouched = () => this.currentProject === project && this.editor.value === this.baseContent;
        if (!project || !untouched()) return;
        
        try {
            const response = await fetch(`/api/projects/${project.id}`);
            if (!response.ok) return;
            const content = await response.text();
            if (!untouched() || content === this.baseContent) return;
            
            this.editor.value = content;
            this.setBase(content, response);
            this.updatePreview();
            
        } catch (error) {
            console.error('Failed to sync project:', error);
        }
    }

    hasTicketKey() {
        return /^<!--[ \t]*tickets:/m.test(this.editor.value);
    }

    // Explicit save: also numbers new tasks. Autosave does not, so that text
    // never moves under the cursor while typing.
    saveAndNumber() {
        return this.saveCurrentProject(false, this.hasTicketKey() ? { assign_tickets: true } : null);
    }

    assignTickets() {
        if (!this.currentProject) return;
        if (this.hasTicketKey()) return this.saveAndNumber();
        
        const key = prompt('Ключ проекта, например SITE. Все незакрытые задачи получат номера SITE-1, SITE-2…\n' +
            'Оставьте поле пустым, чтобы подобрать ключ по названию.', '');
        if (key === null) return;
        return this.saveCurrentProject(false, { assign_tickets: true, ticket_key: key.trim() || 'auto' });
    }

    // Show the numbered content, unless the user has typed something meanwhile
    applyNumbered(sent, numbered) {
        if (numbered === sent || this.editor.value !== sent) return;
        const fromEnd = sent.slice(this.editor.selectionEnd).split('\n');
        const scroll = this.editor.scrollTop;
        this.editor.value = numbered;
        // Numbers are added near line starts: keep the line and the distance to its end
        const lines = numbered.split('\n');
        const row = lines.length - fromEnd.length;
        const pos = lines.slice(0, row + 1).join('\n').length - fromEnd[0].length;
        this.editor.setSelectionRange(pos, pos);
        this.editor.scrollTop = scroll;
    }

    // force = true overwrites the file even if it was changed externally
    async saveCurrentProject(force = false, tickets = null) {
        if (!this.currentProject) return;
        const project = this.currentProject;
        const content = this.editor.value;
        
        try {
            const response = await fetch(`/api/projects/${project.id}`, {
                method: 'PUT',
                headers: {
                    'Content-Type': 'application/json',
                },
                body: JSON.stringify({
                    content,
                    revision: force ? '' : this.baseRevision,
                    ...tickets
                })
            });
            if (this.currentProject !== project) return;
            
            if (response.status === 409) {
                this.showConflictBanner();
                return;
            }
            
            if (response.status === 400) {
                alert((await response.json()).error);
                return;
            }
            
            if (!response.ok) {
                throw new Error('Failed to save project');
            }
            
            const saved = tickets ? await response.text() : content;
            this.applyNumbered(content, saved);
            this.setBase(saved, response);
            this.hasUnsavedChanges = this.editor.value !== saved;
            this.hideConflictBanner();
            this.updatePreview();
            
        } catch (error) {
            console.error('Failed to save project:', error);
            alert('Failed to save project');
        }
    }

    async reloadCurrentProject() {
        if (!this.currentProject) return;
        
        try {
            const response = await fetch(`/api/projects/${this.currentProject.id}`);
            if (!response.ok) {
                throw new Error('Failed to reload project');
            }
            
            const content = await response.text();
            this.editor.value = content;
            this.setBase(content, response);
            this.hasUnsavedChanges = false;
            this.hideConflictBanner();
            this.updatePreview();
            
        } catch (error) {
            console.error('Failed to reload project:', error);
            alert('Failed to reload project');
        }
    }

    insertTodayHeader() {
        if (!this.currentProject) return;
        
        const today = new Date().toISOString().split('T')[0];
        const header = `## ${today}`;
        const cursor = this.editor.selectionStart;
        const content = this.editor.value;
        
        // Check if today's header already exists
        if (content.includes(header)) {
            // Jump to today's section
            const index = content.indexOf(header);
            this.editor.focus();
            this.editor.setSelectionRange(index, index);
            return;
        }
        
        // Insert today's header at cursor or end of file
        const newContent = content.substring(0, cursor) + 
                          (cursor > 0 && content[cursor - 1] !== '\n' ? '\n\n' : '\n') +
                          header + '\n\n' +
                          content.substring(cursor);
        
        this.editor.value = newContent;
        
        // Position cursor after the header
        const newCursor = content.substring(0, cursor).length + header.length + 3;
        this.editor.focus();
        this.editor.setSelectionRange(newCursor, newCursor);
        
        this.handleEditorChange();
    }

    async updatePreview() {
        if (!this.currentProject) return;
        
        try {
            const response = await fetch(`/api/projects/${this.currentProject.id}/render`, {
                method: 'POST',
                headers: {
                    'Content-Type': 'application/json',
                },
                body: JSON.stringify({
                    content: this.editor.value
                })
            });
            
            if (response.ok) {
                const html = await response.text();
                this.preview.innerHTML = html;
            } else {
                // Fallback: just show the raw markdown in a pre tag
                this.preview.innerHTML = `<pre>${this.escapeHtml(this.editor.value)}</pre>`;
            }
        } catch (error) {
            console.error('Failed to update preview:', error);
            // Fallback: just show the raw markdown in a pre tag
            this.preview.innerHTML = `<pre>${this.escapeHtml(this.editor.value)}</pre>`;
        }
    }

    switchTab(tab) {
        // Update tab buttons
        this.tabBtns.forEach(btn => {
            btn.classList.toggle('active', btn.dataset.tab === tab);
        });
        
        // Update panes
        document.querySelectorAll('.editor-pane').forEach(pane => {
            pane.classList.toggle('active', pane.dataset.pane === tab);
        });
        
        if (tab === 'preview') {
            this.updatePreview();
        } else if (tab === 'tasks-view') {
            this.loadTasksView();
        } else if (tab === 'requirements-preview') {
            this.updateRequirementsPreview();
        } else if (tab === 'architecture-preview') {
            this.updateArchitecturePreview();
        }
    }

    async handleSearch(query) {
        if (!query.trim()) {
            if (this.currentProject) {
                this.showEditor();
            } else {
                this.showWelcome();
            }
            return;
        }
        
        try {
            const response = await fetch(`/api/search?q=${encodeURIComponent(query)}`);
            const data = await response.json();
            
            this.renderSearchResults(data);
            this.showSearch();
            
        } catch (error) {
            console.error('Search failed:', error);
        }
    }

    renderSearchResults(data) {
        const { query, results } = data;
        
        if (results.length === 0) {
            this.searchContent.innerHTML = `
                <div class="search-result">
                    <div class="search-result-header">No results found for "${query}"</div>
                </div>
            `;
            return;
        }
        
        this.searchContent.innerHTML = results.map(result => `
            <div class="search-result" onclick="app.openSearchResult('${result.project_id}', ${result.line_number})">
                <div class="search-result-header">
                    ${this.escapeHtml(result.project_name)} (line ${result.line_number})
                </div>
                <div class="search-result-line">
                    ${this.highlightSearchTerm(result.line, query)}
                </div>
                <div class="search-result-context">
                    <pre>${result.context.map(line => this.escapeHtml(line)).join('\n')}</pre>
                </div>
            </div>
        `).join('');
    }

    highlightSearchTerm(text, term) {
        const escaped = this.escapeHtml(text);
        const regex = new RegExp(`(${this.escapeRegex(term)})`, 'gi');
        return escaped.replace(regex, '<mark>$1</mark>');
    }

    escapeRegex(string) {
        return string.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
    }

    async openSearchResult(projectId, lineNumber) {
        // Find and load the project
        const projects = await this.fetchProjects();
        const project = projects.find(p => p.id === projectId);
        
        if (project) {
            await this.loadProject(project);
            
            // Jump to the line (approximate)
            setTimeout(() => {
                const lines = this.editor.value.split('\n');
                let position = 0;
                for (let i = 0; i < lineNumber - 1 && i < lines.length; i++) {
                    position += lines[i].length + 1; // +1 for newline
                }
                
                this.editor.focus();
                this.editor.setSelectionRange(position, position);
            }, 100);
        }
    }

    clearSearch() {
        this.searchInput.value = '';
        if (this.currentProject) {
            this.showEditor();
        } else {
            this.showWelcome();
        }
    }

    showCreateProjectModal() {
        this.createProjectModal.style.display = 'flex';
        this.projectNameInput.value = '';
        this.projectNameInput.focus();
    }

    hideCreateProjectModal() {
        this.createProjectModal.style.display = 'none';
    }

    async createProject() {
        const name = this.projectNameInput.value.trim();
        
        if (!name) {
            alert('Please enter a project name');
            return;
        }
        
        try {
            const response = await fetch('/api/projects', {
                method: 'POST',
                headers: {
                    'Content-Type': 'application/json',
                },
                body: JSON.stringify({ name })
            });
            
            if (!response.ok) {
                const error = await response.json();
                throw new Error(error.error || 'Failed to create project');
            }
            
            const result = await response.json();
            
            this.hideCreateProjectModal();
            this.loadProjects();
            
            // Load the new project
            setTimeout(async () => {
                const projects = await this.fetchProjects();
                const project = projects.find(p => p.id === result.id);
                if (project) {
                    this.loadProject(project);
                }
            }, 100);
            
        } catch (error) {
            console.error('Failed to create project:', error);
            alert(error.message);
        }
    }

    async deleteProject(project) {
        const confirmMessage = `Are you sure you want to delete "${project.name}"?\n\nThis action cannot be undone.`;
        
        if (!confirm(confirmMessage)) {
            return;
        }
        
        try {
            const response = await fetch(`/api/projects/${project.id}`, {
                method: 'DELETE'
            });
            
            if (!response.ok) {
                const error = await response.json();
                throw new Error(error.error || 'Failed to delete project');
            }
            
            // If we were viewing this project, show welcome screen
            if (this.currentProject && this.currentProject.id === project.id) {
                this.currentProject = null;
                this.editor.value = '';
                this.hasUnsavedChanges = false;
                this.hideConflictBanner();
                this.showWelcome();
            }
            
            // Refresh project list
            this.loadProjects();
            
        } catch (error) {
            console.error('Failed to delete project:', error);
            alert(error.message);
        }
    }

    toggleTheme() {
        const app = document.querySelector('.app');
        const currentTheme = app.dataset.theme;
        const newTheme = currentTheme === 'dark' ? 'light' : 'dark';
        
        app.dataset.theme = newTheme;
        this.themeToggle.textContent = newTheme === 'dark' ? '🌙' : '☀️';
        
        // Save theme preference
        localStorage.setItem('theme', newTheme);
    }

    loadTheme() {
        const savedTheme = localStorage.getItem('theme') || 'dark';
        const app = document.querySelector('.app');
        
        app.dataset.theme = savedTheme;
        this.themeToggle.textContent = savedTheme === 'dark' ? '🌙' : '☀️';
    }

    handleKeyboard(e) {
        // Ctrl/Cmd shortcuts
        if (e.ctrlKey || e.metaKey) {
            switch (e.key) {
                case 's':
                    e.preventDefault();
                    this.saveAndNumber();
                    break;
                case 't':
                    e.preventDefault();
                    this.insertTodayHeader();
                    break;
                case 'd':
                    e.preventDefault();
                    this.insertTaskTemplate();
                    break;
                case '/':
                    e.preventDefault();
                    this.switchTab(this.tabBtns[0].classList.contains('active') ? 'preview' : 'editor');
                    break;
                case 'p':
                    e.preventDefault();
                    this.searchInput.focus();
                    break;
            }
        }
        
        // Escape key
        if (e.key === 'Escape') {
            if (this.createProjectModal.style.display === 'flex') {
                this.hideCreateProjectModal();
            } else if (this.searchInput === document.activeElement) {
                this.clearSearch();
                this.editor.focus();
            }
        }
    }

    insertTaskTemplate() {
        if (!this.currentProject) return;
        
        const cursor = this.editor.selectionStart;
        const content = this.editor.value;
        const template = '- [ ] ';
        
        const newContent = content.substring(0, cursor) + template + content.substring(cursor);
        this.editor.value = newContent;
        
        // Position cursor after template
        const newCursor = cursor + template.length;
        this.editor.focus();
        this.editor.setSelectionRange(newCursor, newCursor);
        
        this.handleEditorChange();
    }

    async loadTasksView() {
        if (!this.currentProject) {
            this.tasksContent.innerHTML = '<div class="no-tasks">No project selected</div>';
            return;
        }

        try {
            const params = new URLSearchParams();
            
            const dateFilter = this.dateFilter.value.trim();
            if (dateFilter) {
                params.append('todate', dateFilter);
            }
            
            if (this.groupByStatus.checked) {
                params.append('group', 'status');
            }

            const url = `/api/projects/${this.currentProject.id}/tasks${params.toString() ? '?' + params.toString() : ''}`;
            const response = await fetch(url);
            
            if (!response.ok) {
                throw new Error('Failed to load tasks');
            }
            
            const data = await response.json();
            this.renderTasksView(data);
            
        } catch (error) {
            console.error('Failed to load tasks:', error);
            this.tasksContent.innerHTML = '<div class="no-tasks">Failed to load tasks</div>';
        }
    }

    renderTasksView(data) {
        // Reset the per-render task registry used by the calendar scheduler.
        this._scheduleTasks = [];

        if (data.total === 0) {
            this.tasksContent.innerHTML = '<div class="no-tasks">No tasks found</div>';
            return;
        }

        let html = `<div class="tasks-summary">Total tasks: ${data.total}</div>`;

        if (data.grouped) {
            // Render grouped tasks
            const groups = data.groups;
            for (const [status, groupData] of Object.entries(groups)) {
                if (groupData.count > 0) {
                    html += this.renderTaskGroup(groupData.title, groupData.tasks);
                }
            }
        } else {
            // Render flat list
            html += this.renderTaskList(data.tasks);
        }

        this.tasksContent.innerHTML = html;
    }

    renderTaskGroup(title, tasks) {
        return `
            <div class="task-group">
                <div class="task-group-header">
                    <div class="task-group-title">${title}</div>
                    <div class="task-group-count">${tasks.length}</div>
                </div>
                ${this.renderTaskList(tasks)}
            </div>
        `;
    }

    renderTaskList(tasks) {
        return tasks.map(task => this.renderTaskItem(task)).join('');
    }

    renderTaskItem(task) {
        const statusIcon = this.getStatusIcon(task.status);
        const metaTags = this.renderTaskMeta(task);
        const note = task.note ? `<div class="task-note">${this.escapeHtml(task.note)}</div>` : '';
        const idx = this._scheduleTasks.push(task) - 1;

        return `
            <div class="task-item">
                <div class="task-item-header">
                    <div class="task-status-icon ${task.status}">${statusIcon}</div>
                    <div class="task-text">${task.ticket ? `<span class="task-ticket">${task.ticket}</span> ` : ''}${this.inlineMarkdown(task.text)}</div>
                    ${task.date ? `<div class="task-date">${task.date}</div>` : ''}
                    <button class="task-cal-btn" data-task-idx="${idx}" title="Schedule in Google Calendar">📅</button>
                </div>
                ${metaTags ? `<div class="task-meta">${metaTags}</div>` : ''}
                ${note}
            </div>
        `;
    }

    getStatusIcon(status) {
        switch (status) {
            case 'done':
                return '✓';
            case 'paused':
                return '⏸';
            default:
                return '';
        }
    }

    openScheduler(btn) {
        const taskItem = btn.closest('.task-item');
        if (!taskItem) return;

        // Toggle: if this task already has an open scheduler, close it.
        const existing = taskItem.querySelector('.task-scheduler');
        if (existing) { existing.remove(); return; }
        // Only one scheduler open at a time.
        document.querySelectorAll('.task-scheduler').forEach(el => el.remove());

        const task = this._scheduleTasks[parseInt(btn.dataset.taskIdx, 10)];
        if (!task) return;

        const now = new Date();
        const pad = n => String(n).padStart(2, '0');
        const dateVal = `${now.getFullYear()}-${pad(now.getMonth() + 1)}-${pad(now.getDate())}`;
        const timeVal = `${pad((now.getHours() + 1) % 24)}:00`;

        const panel = document.createElement('div');
        panel.className = 'task-scheduler';
        panel.innerHTML = `
            <input type="date" class="sched-date" value="${dateVal}">
            <input type="time" class="sched-time" value="${timeVal}">
            <input type="number" class="sched-dur" value="60" min="5" step="5" title="Duration (minutes)">
            <span class="sched-dur-label">мин</span>
            <button class="btn btn-sm btn-primary sched-add">В календарь</button>
            <button class="btn btn-sm btn-secondary sched-cancel">Отмена</button>
            <span class="sched-status"></span>
        `;
        taskItem.appendChild(panel);

        panel.querySelector('.sched-cancel').addEventListener('click', () => panel.remove());
        panel.querySelector('.sched-add').addEventListener('click', () => this.submitSchedule(panel, task));
    }

    async submitSchedule(panel, task) {
        const date = panel.querySelector('.sched-date').value;
        const time = panel.querySelector('.sched-time').value;
        const dur = parseInt(panel.querySelector('.sched-dur').value, 10) || 60;
        const statusEl = panel.querySelector('.sched-status');
        if (!date || !time) { statusEl.textContent = 'Укажите дату и время'; return; }

        // Build an RFC3339 start with the local timezone offset.
        const local = new Date(`${date}T${time}:00`);
        const offMin = -local.getTimezoneOffset();
        const sign = offMin >= 0 ? '+' : '-';
        const p2 = n => String(Math.abs(n)).padStart(2, '0');
        const start = `${date}T${time}:00${sign}${p2(Math.floor(Math.abs(offMin) / 60))}:${p2(Math.abs(offMin) % 60)}`;

        statusEl.textContent = '…';
        try {
            const resp = await fetch('/api/calendar/event', {
                method: 'POST',
                headers: { 'Content-Type': 'application/json' },
                body: JSON.stringify({
                    summary: task.text,
                    description: task.note || '',
                    start: start,
                    duration_min: dur
                })
            });
            const data = await resp.json().catch(() => ({}));
            if (resp.status === 201) {
                const link = data.html_link
                    ? `<a href="${data.html_link}" target="_blank" rel="noopener">открыть</a>`
                    : 'готово';
                panel.innerHTML = `<span class="sched-ok">✓ Добавлено в календарь — ${link}</span>`;
            } else if (resp.status === 403) {
                statusEl.innerHTML = 'Нет доступа к календарю — <a href="/api/auth/google/login">войти заново</a>';
            } else {
                statusEl.textContent = data.error ? `Ошибка: ${data.error}` : 'Не удалось создать событие';
            }
        } catch (error) {
            statusEl.textContent = 'Сетевая ошибка';
        }
    }

    renderTaskMeta(task) {
        let meta = [];
        
        if (task.tags && task.tags.length > 0) {
            meta.push(...task.tags.map(tag => `<span class="task-tag">#${tag}</span>`));
        }
        
        if (task.assignee) {
            meta.push(`<span class="task-assignee">@${task.assignee}</span>`);
        }
        
        if (task.priority) {
            meta.push(`<span class="task-priority ${task.priority}">!${task.priority}</span>`);
        }
        
        return meta.join('');
    }

    // Requirements functionality
    handleRequirementsChange() {
        this.hasUnsavedChanges = true;
        this.debouncedSaveRequirements();
    }

    debouncedSaveRequirements() {
        clearTimeout(this.requirementsTimer);
        this.requirementsTimer = setTimeout(() => {
            this.saveRequirements();
        }, 1500);
    }

    async saveRequirements() {
        if (!this.currentProject) return;

        try {
            const content = this.requirementsEditor.value;
            const response = await fetch(`/api/projects/${this.currentProject.id}/requirements`, {
                method: 'PUT',
                headers: {
                    'Content-Type': 'text/plain'
                },
                body: content
            });

            if (response.ok) {
                this.hasUnsavedChanges = false;
                this.hideConflictBanner();
                console.log('Requirements saved');
                await this.syncFromServer();
                this.updateRequirementsPreview();
            } else {
                console.error('Failed to save requirements');
            }
        } catch (error) {
            console.error('Failed to save requirements:', error);
        }
    }

    async loadRequirements() {
        if (!this.currentProject) return;

        try {
            const response = await fetch(`/api/projects/${this.currentProject.id}/requirements`);
            if (response.ok) {
                const content = await response.text();
                this.requirementsEditor.value = content;
                this.updateRequirementsPreview();
                this.hasUnsavedChanges = false;
            }
        } catch (error) {
            console.error('Failed to load requirements:', error);
        }
    }

    async updateRequirementsPreview() {
        if (!this.currentProject) return;

        try {
            const content = this.requirementsEditor.value;
            const response = await fetch(`/api/projects/${this.currentProject.id}/render`, {
                method: 'POST',
                headers: {
                    'Content-Type': 'text/plain'
                },
                body: content
            });

            if (response.ok) {
                const html = await response.text();
                this.requirementsPreview.innerHTML = html;
            }
        } catch (error) {
            console.error('Failed to update requirements preview:', error);
        }
    }

    handleArchitectureChange() {
        this.hasUnsavedChanges = true;
        this.debouncedSaveArchitecture();
    }

    debouncedSaveArchitecture() {
        clearTimeout(this.architectureTimer);
        this.architectureTimer = setTimeout(() => {
            this.saveArchitecture();
        }, 1500);
    }

    async saveArchitecture() {
        if (!this.currentProject) return;

        try {
            const content = this.architectureEditor.value;
            const response = await fetch(`/api/projects/${this.currentProject.id}/architecture`, {
                method: 'PUT',
                headers: { 'Content-Type': 'text/plain' },
                body: content
            });

            if (response.ok) {
                this.hasUnsavedChanges = false;
                this.hideConflictBanner();
                await this.syncFromServer();
                this.updateArchitecturePreview();
            } else {
                console.error('Failed to save architecture');
            }
        } catch (error) {
            console.error('Failed to save architecture:', error);
        }
    }

    async loadArchitecture() {
        if (!this.currentProject) return;

        try {
            const response = await fetch(`/api/projects/${this.currentProject.id}/architecture`);
            if (response.ok) {
                const content = await response.text();
                this.architectureEditor.value = content;
                this.updateArchitecturePreview();
                this.hasUnsavedChanges = false;
            }
        } catch (error) {
            console.error('Failed to load architecture:', error);
        }
    }

    async updateArchitecturePreview() {
        if (!this.currentProject) return;

        try {
            const content = this.architectureEditor.value;
            const response = await fetch(`/api/projects/${this.currentProject.id}/render`, {
                method: 'POST',
                headers: { 'Content-Type': 'text/plain' },
                body: content
            });

            if (response.ok) {
                const html = await response.text();
                this.architecturePreview.innerHTML = html;
            }
        } catch (error) {
            console.error('Failed to update architecture preview:', error);
        }
    }

    // Section switching functionality
    switchSection(sectionName) {
        // Update section buttons
        this.sectionBtns.forEach(btn => {
            btn.classList.remove('active');
            if (btn.dataset.section === sectionName) {
                btn.classList.add('active');
            }
        });

        // Update section content
        document.querySelectorAll('.project-section').forEach(section => {
            section.classList.remove('active');
            if (section.dataset.sectionContent === sectionName) {
                section.classList.add('active');
            }
        });

        // Load appropriate content
        if (sectionName === 'requirements') {
            this.loadRequirements();
        } else if (sectionName === 'architecture') {
            this.loadArchitecture();
        } else if (sectionName === 'tasks') {
            // Tasks content is loaded when project is opened
            // Check if we need to update the tasks view
            if (document.querySelector('[data-tab="tasks-view"].active')) {
                this.loadTasksView();
            }
        }
    }

    // AI Chat functionality (moved below)

    async getProjectContext() {
        if (!this.currentProject) return '';
        
        try {
            const response = await fetch(`/api/projects/${this.currentProject.id}/context`);
            const context = await response.json();
            return context.summary || '';
        } catch (error) {
            console.error('Failed to get project context:', error);
            return '';
        }
    }

    addAiMessage(container, sender, content) {
        const messageDiv = document.createElement('div');
        messageDiv.className = `ai-message ${sender}`;
        
        const avatar = document.createElement('div');
        avatar.className = 'ai-avatar';
        avatar.textContent = sender === 'user' ? '👤' : '🤖';
        
        const contentDiv = document.createElement('div');
        contentDiv.className = 'ai-content';
        
        if (sender === 'ai') {
            // Parse markdown-like content for AI responses
            contentDiv.innerHTML = this.parseAiResponse(content);
        } else {
            contentDiv.innerHTML = this.escapeHtml(content).replace(/\n/g, '<br>');
        }
        
        messageDiv.appendChild(avatar);
        messageDiv.appendChild(contentDiv);
        
        container.appendChild(messageDiv);
        container.scrollTop = container.scrollHeight;
    }

    parseAiResponse(content) {
        // Simple markdown parsing for AI responses
        return content
            .replace(/\*\*(.*?)\*\*/g, '<strong>$1</strong>')
            .replace(/\*(.*?)\*/g, '<em>$1</em>')
            .replace(/`(.*?)`/g, '<code>$1</code>')
            .replace(/^- (.*$)/gim, '<li>$1</li>')
            .replace(/(<li>.*<\/li>)/s, '<ul>$1</ul>')
            .replace(/\n\n/g, '</p><p>')
            .replace(/^(.*)$/gm, '<p>$1</p>')
            .replace(/<p><\/p>/g, '')
            .replace(/<p>(<ul>)/g, '$1')
            .replace(/(<\/ul>)<\/p>/g, '$1');
    }

    showTypingIndicator(container) {
        const typingDiv = document.createElement('div');
        typingDiv.className = 'ai-message ai';
        
        const avatar = document.createElement('div');
        avatar.className = 'ai-avatar';
        avatar.textContent = '🤖';
        
        const contentDiv = document.createElement('div');
        contentDiv.className = 'ai-content';
        contentDiv.innerHTML = `
            <div class="ai-typing active">
                Claude is typing
                <div class="ai-typing-dots">
                    <div class="ai-typing-dot"></div>
                    <div class="ai-typing-dot"></div>
                    <div class="ai-typing-dot"></div>
                </div>
            </div>
        `;
        
        typingDiv.appendChild(avatar);
        typingDiv.appendChild(contentDiv);
        container.appendChild(typingDiv);
        container.scrollTop = container.scrollHeight;
        
        return typingDiv;
    }

    addActionButtons(container, response, type) {
        // Check if response contains structured content that can be applied
        if (response.includes('##') || response.includes('- [')) {
            const actionsDiv = document.createElement('div');
            actionsDiv.className = 'ai-message ai';
            
            const avatar = document.createElement('div');
            avatar.className = 'ai-avatar';
            avatar.textContent = '⚡';
            
            const contentDiv = document.createElement('div');
            contentDiv.className = 'ai-content';
            contentDiv.innerHTML = `
                <p>Would you like me to apply this content to your project?</p>
                <div style="margin-top: 12px; display: flex; gap: 8px;">
                    <button class="btn btn-sm btn-primary" onclick="app.applyAiSuggestion('${type}', \`${response.replace(/`/g, '\\`')}\`)">
                        Apply to ${type === 'requirements' ? 'Requirements' : 'Tasks'}
                    </button>
                    <button class="btn btn-sm btn-secondary" onclick="this.parentElement.parentElement.parentElement.parentElement.remove()">
                        Dismiss
                    </button>
                </div>
            `;
            
            actionsDiv.appendChild(avatar);
            actionsDiv.appendChild(contentDiv);
            container.appendChild(actionsDiv);
            container.scrollTop = container.scrollHeight;
        }
    }

    async applyAiSuggestion(type, content) {
        if (type === 'requirements') {
            this.requirementsEditor.value = content;
            this.handleRequirementsChange();
            this.switchTab('requirements-editor');
        } else if (type === 'tasks') {
            this.editor.value = content;
            this.handleEditorChange();
            this.switchTab('editor');
        }
    }

    clearAiChat(type) {
        const messages = type === 'requirements' ? this.requirementsAiMessages : this.tasksAiMessages;
        
        // Keep only the welcome message
        const welcomeMessage = messages.querySelector('.ai-welcome-message');
        messages.innerHTML = '';
        if (welcomeMessage) {
            messages.appendChild(welcomeMessage);
        }
    }

    async checkClaudeStatus() {
        try {
            const response = await fetch('/api/claude/status');
            const status = await response.json();
            
            this.claudeStatus = status;
            this.updateAiButtonsStatus();
            
        } catch (error) {
            console.error('Failed to check Claude status:', error);
            this.claudeStatus = { configured: false, status: 'error' };
            this.updateAiButtonsStatus();
        }
    }

    updateAiButtonsStatus() {
        const buttons = [this.aiRequirementsBtn, this.aiTasksBtn];
        
        buttons.forEach(btn => {
            if (!btn) return;
            
            if (!this.claudeStatus.configured) {
                btn.title = 'Claude API не настроен. Нажмите для инструкций.';
                btn.style.opacity = '0.7';
            } else {
                btn.title = 'Claude AI Assistant готов к работе';
                btn.style.opacity = '1';
            }
        });
    }

    async sendAiMessage(type) {
        // Проверяем статус Claude перед отправкой
        if (!this.claudeStatus?.configured) {
            const messages = type === 'requirements' ? this.requirementsAiMessages : this.tasksAiMessages;
            this.addAiMessage(messages, 'ai', this.getClaudeSetupMessage());
            return;
        }

        const input = type === 'requirements' ? this.requirementsAiInput : this.tasksAiInput;
        const messages = type === 'requirements' ? this.requirementsAiMessages : this.tasksAiMessages;
        const sendBtn = type === 'requirements' ? this.sendRequirementsAiBtn : this.sendTasksAiBtn;
        
        const message = input.value.trim();
        if (!message) return;

        // Disable send button
        sendBtn.disabled = true;
        sendBtn.textContent = 'Sending...';

        // Add user message to chat
        this.addAiMessage(messages, 'user', message);
        
        // Clear input
        input.value = '';
        
        // Show typing indicator
        const typingDiv = this.showTypingIndicator(messages);

        try {
            // Get project context
            const context = await this.getProjectContext();
            
            // Send message to Claude
            const response = await fetch('/api/claude/chat', {
                method: 'POST',
                headers: {
                    'Content-Type': 'application/json'
                },
                body: JSON.stringify({
                    message: message,
                    project_id: this.currentProject?.id,
                    context: context,
                    request_type: type
                })
            });

            const result = await response.json();
            
            // Remove typing indicator
            typingDiv.remove();

            if (result.error) {
                this.addAiMessage(messages, 'ai', `❌ **Ошибка:** ${result.error}`);
            } else {
                this.addAiMessage(messages, 'ai', result.response);
                // Add action buttons for applying suggestions
                this.addActionButtons(messages, result.response, type);
            }

        } catch (error) {
            // Remove typing indicator
            typingDiv.remove();
            this.addAiMessage(messages, 'ai', `❌ **Ошибка соединения:** ${error.message}\n\nПроверьте настройки Claude API и подключение к интернету.`);
        }

        // Re-enable send button
        sendBtn.disabled = false;
        sendBtn.textContent = 'Send';
    }

    getClaudeSetupMessage() {
        return `🔧 **Claude API не настроен**

Для использования AI-ассистента необходимо настроить интеграцию с Claude API:

1. **Получите API ключ** на https://console.anthropic.com
2. **Установите переменную окружения:**
   - **MacOS/Linux:** \`export CLAUDE_API_KEY=your-api-key\`
   - **Windows:** \`set CLAUDE_API_KEY=your-api-key\`
3. **Перезапустите EasyTracker**

После настройки вы сможете:
- Генерировать requirements для проектов
- Создавать структурированные задачи  
- Получать помощь в планировании

*API ключ хранится только в переменной окружения и не передается никому кроме официального API Anthropic.*`;
    }

    // Экранирование специальных символов для regex
    escapeRegex(string) {
        return string.replace(/[.*+?^${}()|[\]\\]/g, '\\$&');
    }

    // Обработка клика по чекбоксу задачи в preview режиме
    async toggleTask(checkbox) {
        const projectId = checkbox.dataset.project;
        const isChecked = checkbox.checked;
        
        if (!projectId || !this.currentProjectId || projectId !== this.currentProjectId) {
            return;
        }
        
        try {
            // Получаем текущий контент из редактора
            const content = this.editor.value;
            
            // Найдем строку с этой задачей и обновим её статус
            const lines = content.split('\n');
            const taskText = checkbox.nextElementSibling?.textContent?.trim();
            
            if (!taskText) {
                return;
            }
            
            // Ищем задачу по тексту и обновляем статус (поддерживаем вложенность)
            let updated = false;
            for (let i = 0; i < lines.length; i++) {
                const line = lines[i];
                // Проверяем что строка содержит задачу с нужным текстом (с учетом отступов для вложенности)
                const taskRegex = new RegExp(`(\\s*)- \\[([ x~])\\]\\s+${this.escapeRegex(taskText)}`);
                const match = line.match(taskRegex);
                
                if (match) {
                    const indentation = match[1];
                    if (isChecked) {
                        lines[i] = `${indentation}- [x] ${taskText}`;
                    } else {
                        lines[i] = `${indentation}- [ ] ${taskText}`;
                    }
                    updated = true;
                    break;
                }
            }
            
            if (updated) {
                const newContent = lines.join('\n');
                
                // Обновляем редактор
                this.editor.value = newContent;
                
                // Сохраняем изменения
                await this.saveProject();
                
                // Обновляем preview
                if (this.tabBtns.find(btn => btn.dataset.tab === 'preview' && btn.classList.contains('active'))) {
                    this.updatePreview();
                }
            }
        } catch (error) {
            console.error('Error toggling task:', error);
            // Откатываем состояние чекбокса при ошибке
            checkbox.checked = !checkbox.checked;
        }
    }
}

// Initialize app when DOM is ready
document.addEventListener('DOMContentLoaded', () => {
    window.app = new EasyTracker();
    app.loadTheme();
});