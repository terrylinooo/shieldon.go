package probes

import "slices"

// PHPFilesGroup is the group that takes every script URL, for an app that
// serves none; it is off by default (DefaultOff).
const PHPFilesGroup = "php_files"

// DefaultOff returns the groups switched off unless a site switches them
// on: PHPFilesGroup. A group too likely to take an ordinary site's paths
// joins it when added, so a site that never chose gets it off.
func DefaultOff() []string { return []string{PHPFilesGroup} }

// DefaultGroups returns the paths vulnerability scanners try, in groups, as
// Shieldon ships them (PHP DefaultCatalogue::GROUPS): versioned with the
// package, so an update brings the paths scanners took up since. A fresh
// copy is returned on each call.
//
// The patterns are chosen so that no page of an ordinary site is one: a
// word a site may well use for a page of its own ("backups", "adminer",
// "actuator") is taken at the root only, where scanners try it, and a route
// of the app always wins over a pattern. Left out on purpose:
// /wp-content/uploads/, which old links to a site's images still reach
// after it moved off WordPress.
func DefaultGroups() []ProbeGroup {
	return []ProbeGroup{
		// Secrets, version control and editor files.
		{Name: "dotfiles", Patterns: []string{
			"**/.env", "**/.env.*", "**/.git/", "**/.gitconfig", "**/.git-credentials", "**/.svn/", "**/.hg/",
			"**/.bzr/", "**/.ds_store", "**/.aws/", "**/.ssh/", "**/.htpasswd", "**/.htaccess", "**/.npmrc",
			"**/.docker/", "**/.dockercfg", "**/.kube/", "**/.netrc", "**/.pgpass", "**/.my.cnf", "**/.bash_history",
			"**/.idea/", "**/.vscode/", "**/.travis.yml", "**/.gitlab-ci.yml", "**/.circleci/",
		}},
		// Left out on purpose: /wp-content/uploads/, which old links to
		// a site's images still reach after it moved off WordPress.
		{Name: "wordpress", Patterns: []string{
			"**/wp-login.php", "**/xmlrpc.php", "**/wp-config*", "**/wp-admin/", "**/wp-includes/",
			"**/wp-content/plugins/", "**/wp-content/themes/", "**/wp-content/debug.log", "**/wp-json/",
			"**/wp-cron.php", "**/wp-signup.php", "**/wp-trackback.php", "**/wp-links-opml.php", "**/wp-load.php",
			"**/wp-settings.php", "**/wp-blog-header.php", "**/wp-mail.php", "**/wp-activate.php",
		}},
		{Name: "db_admin", Patterns: []string{
			"**/phpmyadmin*/", "/pma/", "/myadmin/", "**/mysqladmin/", "**/phppgadmin/", "**/adminer*.php",
			"/adminer/", "/dbadmin/", "**/phpminiadmin.php", "**/sqlitemanager/",
		}},
		{Name: "server_info", Patterns: []string{
			"**/phpinfo.php", "**/info.php", "**/php_info.php", "**/php-info.php", "**/phpversion.php", "**/test.php",
			"/server-status", "/server-info", "/nginx_status",
		}},
		// Drupal, Joomla, Magento, TYPO3, Umbraco, Bitrix, vTiger.
		{Name: "cms", Patterns: []string{
			"/core/install.php", "/core/changelog.txt", "**/sites/default/settings.php", "/administrator/manifests/",
			"/administrator/index.php", "**/configuration.php*", "/app/etc/local.xml", "/app/etc/env.php",
			"/downloader/", "/magento_version", "/typo3/", "/typo3conf/", "/umbraco/", "/bitrix/", "/vtigercrm/",
		}},
		// Debug and admin tools of frameworks. Laravel's (Ignition,
		// Telescope, Horizon, Debugbar) are probes only where they are
		// not installed: once they are, their routes win.
		{Name: "frameworks", Patterns: []string{
			"/_ignition/", "/telescope/", "/horizon/", "/_debugbar/", "**/vendor/phpunit/", "**/eval-stdin.php",
			"/actuator/", "/_profiler/", "/_wdt/", "/app_dev.php", "/rails/info/", "/debug/default/view",
			"/debug/pprof/", "/__debug__/", "**/elmah.axd", "**/trace.axd",
		}},
		{Name: "config_files", Patterns: []string{
			"/config.json", "/config.php.bak", "/config.php~", "/config.yml", "/config.yaml", "**/web.config",
			"**/appsettings.json", "/docker-compose.yml", "/docker-compose.yaml", "/dockerfile", "/.dockerenv",
			"/sftp-config.json", "/secrets.json", "/database.yml", "**/config/database.yml", "/phpunit.xml",
			"/composer.json", "/composer.lock", "/settings.py",
		}},
		// Archives and dumps at the root, where a careless deploy
		// leaves them, and SQL dumps anywhere.
		{Name: "backups", Patterns: []string{
			"**/*.sql", "**/*.sql.gz", "**/*.sql.zip", "**/*.sql.bz2", "**/*.sql.tar.gz", "/*.zip", "/*.tar",
			"/*.tar.gz", "/*.tgz", "/*.rar", "/*.7z", "/*.bak", "/backup/", "/backups/", "**/*.php.bak",
			"**/*.php.old", "**/*.php.save", "**/*.php.swp", "**/*.php~", "**/*.php.orig",
		}},
		{Name: "webshells", Patterns: []string{
			"**/shell*.php", "**/cmd.php", "**/c99.php", "**/c100.php", "**/r57.php", "**/wso*.php", "**/alfa*.php",
			"**/b374k*.php", "**/webshell*.php", "**/indoxploit*.php", "**/xleet*.php", "**/marijuana.php",
			"**/bypass.php", "**/tinyfilemanager.php", "**/filemanager.php", "**/fm.php",
		}},
		// Routers and cameras, VPN gateways (Cisco, Fortinet, Pulse,
		// Palo Alto, F5), Exchange, Java app servers (Tomcat, JBoss,
		// WebLogic), Solr.
		{Name: "devices", Patterns: []string{
			"/boaform/", "/hnap1/", "/gponform/", "/goform/", "**/cgi-bin/", "/setup.cgi", "/tmunblock.cgi",
			"/+cscoe+/", "/remote/fgt_lang", "/remote/logincheck", "/dana-na/", "/global-protect/", "/mgmt/tm/",
			"/tmui/", "/owa/", "/ecp/", "/manager/html", "/jmx-console/", "/web-console/", "/invoker/", "/wls-wsat/",
			"/_async/", "/solr/admin/", "/stalker_portal/",
		}},
		// Off by default: every script URL, for an app that serves none.
		{Name: "php_files", Patterns: []string{
			"**/*.php", "**/*.php3", "**/*.php5", "**/*.php7", "**/*.phtml", "**/*.asp", "**/*.aspx", "**/*.jsp",
			"**/*.cgi", "**/*.pl",
		}},
	}
}

// Groups returns DefaultGroups but those off, in their order (PHP
// DefaultCatalogue::groups). PHP's default argument is DefaultOff().
func Groups(off []string) []ProbeGroup {
	var groups []ProbeGroup
	for _, group := range DefaultGroups() {
		if !slices.Contains(off, group.Name) {
			groups = append(groups, group)
		}
	}
	return groups
}
