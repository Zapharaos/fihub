# 4. Comptes et courtiers

## Notions

- Un **courtier** (ou fournisseur) est l'établissement : banque, courtier, plateforme crypto…
- Un **compte** est une enveloppe précise chez ce fournisseur (PEA, CTO, livret, wallet…). **Toute transaction est rattachée à un compte.**

## Page Comptes (`/dashboard/accounts`)

En-tête : valeur totale, nombre de comptes affichés, comptes synchronisés (et ceux en erreur), lien vers l'historique des synchros. Un graphique compare la valeur ou la performance des comptes (voir [Graphiques du portefeuille](#graphiques-du-portefeuille)), et des graphiques montrent la répartition **par compte** et **par type de compte**. Les comptes sont groupés (Enveloppes, Épargne, Crypto, Banque, Autre) et filtrables via « Rechercher un compte ou un courtier ».

Colonnes : nom, type, devise, nombre de transactions, état de synchronisation, valeur, plus/moins-value latente.

### Créer un compte

Cliquez sur **Ajouter un compte** puis renseignez :

| Champ | Conseil |
|---|---|
| Fournisseur | Obligatoire. |
| Nom du compte | 1 à 100 caractères, unique parmi vos comptes. |
| Type de compte | Compte bancaire, Courtier, Plateforme crypto, Portefeuille crypto, PEA, PEA-PME, Compte-titres (CTO), Assurance vie, PER, PEE, Livret / épargne, Autre. **Le type détermine le traitement fiscal.** |
| Devise de référence | ex. EUR. |
| N° de compte (facultatif) | IBAN, n° de compte ou adresse de wallet. Pour un compte lié à une banque, l'IBAN fourni par la banque, que vous pouvez corriger. Le formulaire 3916 demande le numéro complet. |
| Date d'ouverture (facultatif) | Utilisée pour les jalons fiscaux (5 ans PEA, 8 ans assurance vie). **Renseignez-la.** |
| Date de clôture (facultatif) | Utilisée pour la liste annuelle des comptes détenus hors de France (voir [Fiscalité](10-taxes.md)). À renseigner avant d'archiver le compte. |
| Pays (facultatif) | Code à deux lettres, seulement s'il diffère du pays du fournisseur (ex. un IBAN français dans une banque étrangère). |
| Suivre les liquidités | Activé : dépôts et retraits sont les flux d'argent et le solde espèces est suivi. Désactivé : chaque achat/vente est traité comme un apport/retrait. |
| Compte archivé | Clôture le compte : masqué par défaut et en lecture seule. |

### Actions sur un compte (menu de ligne)

- **Modifier**, **Importer un fichier**, **Transactions** (liste filtrée sur ce compte), paramètres de **Synchronisation**.
- **Archiver / Désarchiver** : archiver clôture le compte. Il est masqué par défaut mais garde son historique : ses transactions comptent toujours dans vos totaux et graphiques. Un compte archivé est en **lecture seule** : ni modification, ni import, ni synchronisation, ni changement de transaction tant qu'il n'est pas désarchivé. **Afficher les archivés (n)** permet de les revoir ; sur la page d'un courtier, les comptes archivés sont signalés et masqués sauf si vous activez le même interrupteur.
- **Supprimer** : si le compte contient des transactions, une seconde confirmation (« Tout supprimer ») avertit qu'elles seront **définitivement supprimées**. Préférez l'archivage en cas de doute.

### Clés API

Dans le menu du compte > **Synchronisation**, affichées quand la source choisie en a besoin (Binance) : clé, secret et passphrase (seulement si la plateforme en demande une). Elles sont chiffrées et ne sont jamais réaffichées ; vous pouvez les **remplacer** ou les **supprimer**. **Utilisez uniquement des clés en lecture seule**, jamais de droits de retrait ou de trading.

### Détail d'un compte (`/dashboard/accounts/:id`)

Indicateurs (net investi, revenus, frais, performance TWR), le [graphique du portefeuille](#graphiques-du-portefeuille) (réparti par actif ; sur un courtier, aussi par compte) et onglets **Positions** (absent pour les livrets et comptes bancaires, qui ne contiennent que des liquidités), **Transactions récentes**, **Synchronisation** (fournisseur, mode automatique ou manuel, dernière exécution, dernier succès). Les transactions récentes d'un même jour sont triées par date de création. L'onglet ouvert est conservé au retour d'une transaction.

### Graphiques du portefeuille

Les pages d'un compte, d'un courtier, des comptes, des courtiers et des actifs partagent le même graphique :

- Dans la barre : la mesure (**Valeur** ou **Performance %**) et les périodes courantes (1M, YTD, 1A, Tout).
- **Options** ouvre un panneau latéral avec toutes les périodes (dont une plage personnalisée), **Répartir par** (total, compte, courtier ou actif selon la page), le type de graphique (**Ligne** ou **Aire** ; réparti par élément, la vue en aire les empile), la granularité et les **filtres**.
- **Valeur** : valeur, net investi et gain (valeur moins net investi). Survolez le graphique pour lire les chiffres d'un jour.
- **Performance %** : TWR, XIRR, gain et apports nets pour le total ; réparti par élément, le gain rapporté au montant investi dans chaque élément.
- Les **filtres** excluent des comptes, des courtiers ou des actifs du graphique seulement : rien n'est masqué ailleurs et ils sont réinitialisés quand vous quittez la page. Un actif exclu est retiré de la valeur ; ses achats comptent comme des retraits et ses ventes et revenus comme des apports, donc le net investi et le TWR sont ceux du reste du portefeuille. Exclure un compte ou un courtier le retire entièrement.

Le graphique ne modifie pas les tableaux en dessous (positions, transactions récentes, comptes).

## Page Courtiers (`/dashboard/brokers`)

Liste des courtiers que vous utilisez avec leur nombre de comptes, un graphique qui les compare (voir [Graphiques du portefeuille](#graphiques-du-portefeuille)), et des graphiques de **répartition par courtier** et de **plus-values latentes par courtier**.

### Ajouter un courtier (`/dashboard/brokers/add`)

1. **Sélectionnez un courtier** dans la liste gérée par l'administrateur.
2. **Ajouter le courtier**.

La synchronisation automatique se configure ensuite compte par compte, depuis les paramètres de **Synchronisation** de chaque compte.

Le détail d'un courtier (`/dashboard/brokers/:id`) affiche la même vue consolidée que le détail d'un compte, avec un onglet **Comptes**. **Modifier** (ici ou dans le menu de ligne de la liste) renseigne le nom légal, l'adresse, le pays et le site web du courtier pour vous uniquement : ils servent à déclarer vos comptes à l'étranger (voir [Fiscalité](10-taxes.md)) et l'emportent sur ceux de l'administrateur. Ils valent pour tous vos comptes chez ce courtier. Retirer un courtier **supprime toutes les transactions associées** (irréversible).
