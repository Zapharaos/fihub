# 4 bis. Connexions bancaires (Enable Banking)

Fihub peut importer automatiquement les comptes et les transactions de votre banque grâce à [Enable Banking](https://enablebanking.com), un agrégateur agréé dans le cadre de la directive européenne DSP2 (PSD2). Ce chapitre explique toute la procédure, de la création de votre application jusqu'au renouvellement du consentement.

## 1. Ce que signifie « BYOK »

BYOK signifie *Bring Your Own Key* (« apportez votre propre clé »). Fihub n'a pas de contrat avec Enable Banking en votre nom : c'est **vous** qui créez une application Enable Banking et qui fournissez à Fihub son identifiant (*application ID*) et sa clé privée. Vous restez propriétaire de l'accès : vous pouvez le révoquer à tout moment, côté Fihub comme côté Enable Banking.

## 2. Créer un compte et une application Enable Banking

1. Créez un compte sur le [Control Panel Enable Banking](https://enablebanking.com/cp/applications).
2. Cliquez sur **Register new application** et choisissez l'environnement :
   - **Sandbox** : banques fictives, idéal pour tester sans risque ;
   - **Production** : vos vraies banques (l'application doit être activée par Enable Banking, en général en liant vos propres comptes).
3. Laissez Enable Banking **générer la paire de clés** dans le navigateur, puis **téléchargez le fichier .pem** de la clé privée. Conservez-le précieusement : il n'est pas possible de le télécharger à nouveau.
4. Dans **Allowed redirect URLs**, enregistrez exactement l'URL de redirection affichée (avec un bouton de copie) dans [Profil → Banques](/profile/bank). Elle est de la forme `<adresse de l'API Fihub>/api/v1/bank/callback`.
5. Validez puis notez l'**application ID** (un UUID) affiché sur la fiche de l'application.

## 3. Saisir les identifiants dans Fihub (`/profile/bank`)

Ouvrez [Profil → Banques](/profile/bank), saisissez l'application ID, déposez le fichier `.pem` (il est lu dans votre navigateur, jamais envoyé ailleurs qu'à Fihub), choisissez *Sandbox* ou *Production* selon votre application, puis cliquez sur **Enregistrer**. Fihub vérifie immédiatement les identifiants auprès d'Enable Banking.

## 4. Connecter une banque

1. Cliquez sur **Ajouter une banque**.
2. Choisissez le pays, puis recherchez votre banque dans la liste.
3. Vous êtes redirigé vers votre banque pour vous authentifier et autoriser l'accès en lecture.
4. De retour sur la page **Comptes**, un message confirme la connexion ; les comptes et leurs transactions sont importés.

### Quels comptes sont concernés ?

Enable Banking passe par la directive européenne DSP2, qui oblige les banques à ouvrir uniquement les **comptes de paiement** (compte courant).

- **Livret A, LEP, LDDS et autres livrets** : importés seulement si votre banque choisit de les exposer. Sur l'écran de consentement de la banque, vérifiez qu'ils sont proposés et cochés.
- **PEA, compte-titres (CTO), assurance-vie** : hors du champ de la DSP2, ils ne peuvent pas être connectés. Utilisez l'[import de fichiers](/help/imports) ou la synchronisation d'un courtier.

## 5. Synchronisation automatique

Les connexions actives sont synchronisées automatiquement en arrière-plan (toutes les 6 heures par défaut). Les doublons sont détectés et ignorés. Vous pouvez aussi lancer une synchronisation immédiate avec le bouton **Synchroniser**.

Les comptes importés depuis une banque sont synchronisés **par leur connexion bancaire**, pas par les « Paramètres de synchronisation » (clés API, adresses) des autres comptes. Sur ces comptes, depuis la liste des **Comptes** (menu ⋮ ou bouton ⟳) ou depuis l'en-tête de la page de détail du compte :

- **Synchroniser** lance une synchronisation immédiate de la connexion (tous les comptes de cette banque) ;
- **Connexion bancaire** affiche la banque, le statut de la connexion, la date d'expiration du consentement et la dernière synchronisation, avec un lien **Gérer la connexion** vers `/profile/bank` (renouvellement, suppression).

Chaque synchronisation (manuelle, automatique, ou initiale juste après la connexion) apparaît dans l'**Historique des synchronisations** de chaque compte lié : onglet **Synchronisation** de la page du compte, lien **Historique des synchronisations** de la fenêtre « Connexion bancaire », ou page **Historique des synchros** (fournisseur « Enable Banking »). On y retrouve la date, la durée, le statut, le nombre de transactions importées et de doublons, et l'erreur éventuelle.

## 5 bis. Classement automatique des opérations

À chaque synchronisation, Fihub classe les opérations bancaires importées :

- **Intérêts** (`INTEREST`) : code bancaire ISO 20022 de la famille intérêts (`…-INTR`) ou libellé contenant « intérêts », « interets », « interest » ou « rémunération ». Un intérêt débiteur (agios) est classé en frais.
- **Frais** (`FEE`) : code `CHRG`, `FEES` ou `COMM`, ou libellé contenant « frais », « commission », « cotisation », « agios » ou « fee ».
- **Virements internes** (`TRANSFER_OUT` / `TRANSFER_IN`) : un débit et un crédit de même montant et même devise entre deux de vos comptes, à 3 jours d'écart au plus (ou dont l'IBAN de la contrepartie est celui d'un de vos comptes). Les deux côtés sont reliés : la fiche de l'opération propose « Voir l'autre côté du virement ». Ils ne comptent ni en revenus ni en dépenses.
- Sinon **Dépôt** (`DEPOSIT`, argent entrant) ou **Retrait** (`WITHDRAWAL`, argent sortant).

La fiche d'une opération bancaire affiche aussi la contrepartie, son IBAN, le code d'opération, le code commerçant (MCC) et le libellé brut ; les notes restent un libellé lisible.

**Corriger le type** : modifiez l'opération (bouton « Modifier » ou « Changer le type ») et choisissez un autre type. Le type devient « Type modifié » et n'est plus jamais recalculé par la synchronisation ; les opérations classées automatiquement portent la mention « Classé automatiquement ».

**Tableau de bord** : la carte « Flux bancaires » de l'aperçu montre, sur 12 mois, les revenus, les dépenses et le solde net mensuels de vos comptes bancaires, convertis dans votre devise d'analyse. Les virements internes sont exclus, les intérêts comptent en revenus (et apparaissent aussi dans « Dividendes & intérêts »), les frais en dépenses. Sans compte bancaire, la carte propose de connecter une banque.

## 5b. Revenus et dépenses

La page [Trésorerie](/dashboard/cash-flow) liste les mois d'une année, ou les 12 derniers mois : revenus, dépenses, ce que vous avez épargné (revenus moins dépenses) et investi. La colonne État dit ce qu'il reste à faire : le mois en cours, les paiements à catégoriser, les mois vérifiés, et ceux qui ont changé depuis. Au-dessus, un graphique met côte à côte les revenus et les dépenses de chaque mois, et un autre répartit les dépenses de l'année entre les catégories. L'onglet Analyse est décrit plus bas. Vos catégories, budgets et règles sont derrière le bouton « Catégories et règles ».

**Le détail d'un mois** : cliquez sur un mois pour l'ouvrir, ou sur le Total pour l'année entière (ou les 12 derniers mois). Les flèches passent à la période précédente ou suivante. Le détail tient en trois onglets : Résumé (revenus et dépenses par catégorie), Transactions (tous les paiements, avec les bénéficiaires et les paiements qui ont coûté le plus) et Comparaison. Le Résumé liste les revenus, puis les dépenses, chacun avec son total et ses catégories ; les dépenses montrent aussi les budgets. Dans les Transactions, l'argent reçu est en vert avec un « + », et Tout / Dépenses / Revenus choisit ce qui est listé. Pour un mois, le Résumé montre aussi la répartition des dépenses entre les catégories, et leur cumul jour après jour à côté du mois précédent. Pour une année, son graphique montre les catégories mois par mois, empilées ou en courbes. Vos sept plus grandes catégories de l'année ont leur couleur et les plus petites sont additionnées dans « Autres » : survolez-la dans la légende pour voir leurs noms. Cliquez sur une catégorie de la légende pour la masquer (par exemple le loyer, pour mieux voir les autres), puis de nouveau pour l'afficher, ou cochez les catégories à afficher dans la liste au-dessus du graphique : les deux correspondent toujours, et le tableau ne change pas. Cliquez sur une catégorie du tableau pour lister ses paiements ; elle est alors seule dans le graphique, jusqu'à ce que vous cliquiez sur « Tout afficher ». Les montants sont convertis dans votre devise d'analyse.

**Comparer** : les chiffres de l'onglet Résumé montrent l'évolution par rapport au mois précédent et au même mois de l'an dernier (à l'année précédente, pour une année). L'onglet Comparaison liste les catégories qui ont changé, les revenus puis les dépenses, la plus grande différence en premier. Choisissez-y avec quoi comparer. Pour un mois : votre moyenne sur 12 mois (les 12 précédents, ou moins si votre historique est plus court), le mois précédent, le même mois l'an dernier ou n'importe quel autre mois. Pour une année : n'importe quelle autre année ; une année en cours est comparée aux mêmes mois.

**Vérifier un mois** : une fois un mois passé en revue, cliquez sur « Marquer comme vérifié » en haut. La liste l'affiche alors comme vérifié ; la croix à côté de la date retire la vérification. Si un paiement d'un mois vérifié est ensuite ajouté, supprimé, modifié ou reclassé (par une synchronisation ou une nouvelle règle, par exemple), la page vous signale que le mois a changé depuis.

**Fin de mois estimée**, dans le Résumé du mois en cours : ce qui est déjà dépensé, plus les paiements récurrents à venir, plus vos dépenses habituelles pour les jours restants (la moyenne de 6 mois passés au plus, sans les paiements récurrents). Elle indique aussi les budgets qui devraient être dépassés, et vers quel jour. C'est une estimation : une dépense exceptionnelle ne se prévoit pas.

**Analyse** : cet onglet de la liste regarde l'ensemble de vos paiements, quelle que soit l'année affichée.

- **Paiements récurrents** : abonnements, loyer, assurances... payés toutes les semaines, toutes les 2 semaines, ou tous les 1, 2, 3, 6 ou 12 mois, avec la prochaine date, un changement de prix, et ceux qui sont nouveaux, en retard ou qui semblent arrêtés. Ils sont reconnus d'après le bénéficiaire, les dates et les montants : il en faut 4 du même montant pour un paiement hebdomadaire, 3 pour un mensuel et 2 pour un annuel, un historique court en trouve donc moins. Cliquez sur la fréquence pour en choisir une autre quand elle est fausse. Retirez une erreur avec la croix (elle passe dans « Non récurrents », d'où vous pouvez la reprendre), et choisissez un bénéficiaire manquant dans la liste. Le choix vaut pour tous les paiements de ce bénéficiaire.
- **Budgets sur les 12 derniers mois** : pour chaque catégorie avec un budget, les mois complets où il a été tenu ou dépassé, et votre moyenne. À partir de 3 mois, un montant est proposé quand le budget est souvent dépassé ou toujours loin d'être atteint ; changez-le dans Catégories et règles.
- **Dépenses dans le temps** : jusqu'à 7 catégories ensemble, ou le total, sur 12 mois, 3 ans, ou année par année (jusqu'à 20 ans) en moyenne par mois complet. Choisissez Revenus pour les voir à la place. Cliquez sur une courbe dans la légende pour la masquer, puis de nouveau pour l'afficher.

**Exporter** : « Exporter », en haut, propose trois fichiers pour la période affichée. Le rapport PDF est fait pour être lu, imprimé ou envoyé : les chiffres clés, les graphiques des dépenses, les revenus et les dépenses par catégorie, les budgets, la comparaison choisie dans l'onglet Comparaison et les paiements. Depuis la liste, il porte sur l'année entière. Il affiche toujours les montants, même si vous les masquez dans l'application. Il liste au plus les 2 000 derniers paiements ; le fichier Excel les contient tous. Le fichier Excel est fait pour travailler sur les chiffres : une feuille pour la synthèse (revenus, dépenses, épargné, investi, vérifié), deux pour les catégories de dépenses et de revenus mois par mois, et une pour les paiements. Le fichier CSV ne contient que les paiements, pour un autre logiciel. Dans les fichiers Excel et CSV, l'argent sortant est négatif.

**Paiements sans catégorie** : le bouton « À catégoriser » les liste tous, quelle que soit leur date, sur la page [Transactions](/dashboard/transactions), avec la catégorie à choisir sur chaque ligne. Quand la même contrepartie a d'autres paiements dans la liste, une règle est proposée pour tous les classer d'un coup. Il se trouve dans l'onglet Transactions et sur la page d'un compte ou d'un courtier (pour ses paiements uniquement), et disparaît quand tout a une catégorie. Sur Transactions, les filtres proposent aussi toutes les catégories. L'argent reçu n'y figure pas : sans catégorie, il va dans « Autres revenus ».

**Comment un paiement reçoit sa catégorie**, dans l'ordre :

1. la catégorie **choisie par vous** sur le paiement, dans la liste de la page ou sur la page de la transaction. Ni une règle ni une synchronisation ne la modifie ; choisissez « Automatique » pour l'annuler ;
2. vos **règles** : « la contrepartie contient *texte* ». La casse et les accents sont ignorés, et le texte le plus long l'emporte. Quand la banque ne donne pas de contrepartie, le texte est cherché dans le libellé ;
3. **« Investissements »** quand le paiement nomme un de vos courtiers (le courtier d'un de vos comptes). Ceux chez qui vous avez aussi un compte bancaire sont ignorés, car un paiement vers eux n'est pas toujours un investissement ;
4. le **code de catégorie marchand** fourni par la banque, pour les paiements par carte. Les frais bancaires vont dans « Frais bancaires », les intérêts et dividendes dans « Intérêts et dividendes ».

Sinon, le paiement est « Sans catégorie », ou dans « Autres revenus » pour l'argent reçu.

**Revenus** : salaire, aides et allocations, loyers perçus, intérêts et dividendes, ventes, et les catégories que vous ajoutez. Pour classer votre salaire chaque mois, ajoutez une règle dans Catégories et règles : « la contrepartie contient *votre employeur* » → « Salaire ». Une règle vers une catégorie de revenus ne s'applique qu'à l'argent reçu, et une règle vers une catégorie de dépenses qu'à l'argent payé et aux remboursements par carte. Une catégorie de revenus n'a pas de budget.

**[Catégories et règles](/dashboard/cash-flow/categories)**, ouverte depuis la page Trésorerie, a trois onglets : Dépenses, Revenus et Règles. Ajoutez, renommez ou supprimez des catégories (le crayon), choisissez une icône ou votre propre image pour chacune (elle est réduite en miniature avant l'envoi), et gérez les règles. Une règle ajoutée ou modifiée s'applique aussi aux paiements passés. Supprimer une catégorie supprime ses règles, et ses paiements reprennent leur catégorie automatique.

**Budgets** : modifiez une catégorie pour lui donner un budget mensuel, dans votre devise d'analyse. Après 3 mois complets, des montants sont proposés d'après ce que vous y avez dépensé sur les 12 derniers : la moyenne et le mois le plus élevé. La liste propose aussi un autre montant quand un budget est dépassé au moins un mois sur deux, ou toujours largement tenu. Le tableau par catégorie affiche alors, pour le mois choisi, la part dépensée et ce qui reste. Vous êtes prévenu une fois par mois quand 80 % puis 100 % d'un budget est dépensé, après une synchronisation bancaire ou au plus tard dans la journée ; désactivez-le dans Paramètres > Notifications > Alertes. Un montant non dépensé n'est pas reporté, et chaque mois garde son propre budget. Modifier une catégorie (le crayon, ou « Historique » sous son nom) affiche tous ses budgets, le dernier en premier : chaque montant s'applique à partir de son mois jusqu'au suivant. « Nouveau montant » change le budget sans toucher aux mois passés. Vous pouvez aussi corriger un ancien montant ou son mois, ou le supprimer : le budget précédent s'applique alors à sa place. Laissez un montant vide pour ne plus avoir de budget à partir de ce mois. Une année additionne les budgets de ses mois.

**Sauvegarde** : les catégories, leurs budgets (y compris les anciens) et leurs règles, ainsi que les catégories choisies à la main, les mois vérifiés et vos choix de paiements récurrents, font partie de la sauvegarde de Profil > Données. La restauration conserve les réglages déjà en place et ne complète que ce qui manque. Un budget est ignoré si votre devise d'analyse diffère de celle de la sauvegarde. La contrepartie et le code marchand fournis par la banque ne font pas partie de la sauvegarde : les paiements restaurés peuvent perdre leur catégorie automatique.

**Ce qui est compté** comme dépense : les retraits et les frais. Les virements internes, les revenus et la catégorie « Investissements » ne sont pas comptés : ajoutez une règle vers « Investissements » pour les virements vers un courtier non reconnu, ou vers une autre catégorie pour un paiement pris à tort pour un investissement (par exemple l'assurance auto de l'assureur qui détient votre assurance vie). La catégorie « Investissements » peut être renommée mais pas supprimée. Un **remboursement par carte** est déduit de sa catégorie ; pour un remboursement par virement, choisissez sa catégorie à la main, sous « Dépenses (remboursement) » dans la liste. Un compte joint compte pour son montant total. Les revenus sont le reste de l'argent reçu, intérêts compris.

## 6. Expiration du consentement (DSP2)

La réglementation DSP2 limite la durée d'un consentement d'accès aux comptes : selon la banque, **entre 90 et 180 jours**. La date d'expiration est affichée pour chaque connexion (« expire dans N j »).

Fihub vous prévient par notification **14 jours, 7 jours et 1 jour** avant l'expiration (J-14, J-7, J-1), puis lorsque le consentement a expiré. Un bandeau s'affiche aussi en haut de l'application avec un bouton **Reconnecter**.

## 7. Renouveler le consentement

Cliquez sur **Reconnecter** dans le bandeau ou sur **Renouveler** dans la liste des connexions : vous repassez par l'authentification de votre banque et une nouvelle période de consentement commence. Vos comptes et votre historique sont conservés.

## 8. Révoquer ou supprimer

- **Supprimer une connexion** révoque la session chez Enable Banking. Les comptes et transactions déjà importés sont conservés ; cochez « Archiver les comptes » pour les masquer.
- **Supprimer les identifiants** efface votre application ID et votre clé de Fihub.
- Vous pouvez aussi révoquer l'accès depuis le Control Panel Enable Banking ou depuis votre banque.

## 9. Dépannage

- `bank-credentials-invalid` : Enable Banking refuse l'application ID ou la clé. Vérifiez que la clé correspond à l'application et que l'environnement (sandbox/production) est le bon.
- `bank-credentials-missing` : aucun identifiant enregistré ; saisissez-les dans Profil → Banques.
- `bank-private-key-invalid` : le fichier n'est pas une clé privée PEM valide (il doit commencer par `-----BEGIN PRIVATE KEY-----` ou `-----BEGIN RSA PRIVATE KEY-----`).
- `bank-environment-invalid` : choisissez « Sandbox » ou « Production ».
- `bank-session-expired` : le consentement a expiré ; renouvelez la connexion.
- `bank-state-invalid` : le retour de la banque a pris trop de temps (plus de 15 minutes) ou a déjà été utilisé ; recommencez l'ajout.
- `bank-country-invalid` / `bank-aspsp-invalid` : pays ou banque inconnus ; choisissez-les dans la liste.
- Erreur 503 : Enable Banking ou la banque est momentanément indisponible ; réessayez plus tard.
- Erreur de redirection chez Enable Banking : l'URL de redirection enregistrée ne correspond pas exactement à celle affichée dans Profil → Banques.

## 10. Sécurité

Votre clé privée est chiffrée (AES-256-GCM) avant d'être stockée et n'est **jamais réaffichée** : Fihub ne montre que l'application ID et une empreinte partielle. L'accès accordé par la banque est en **lecture seule** : aucun paiement ne peut être initié. Vos identifiants bancaires sont saisis uniquement sur le site de votre banque, jamais dans Fihub.
