import * as React from 'react';
import { createFileRoute, Link, useNavigate, useSearch } from '@tanstack/react-router';
import {
  ArrowLeft,
  Calendar,
  Clock,
  Gamepad2,
  Monitor,
  Plus,
  Loader2,
  AlertCircle,
} from 'lucide-react';
import { toast } from 'sonner';
import { api } from '@/api/client';

import { Button } from '@/components/ui/button';
import { Card, CardContent, CardHeader, CardTitle } from '@/components/ui/card';
import { Skeleton } from '@/components/ui/skeleton';
import { PlatformSelectorCompact } from '@/components/ui/platform-selector';
import type { PlatformSelection } from '@/components/ui/platform-selector';
import {
  PlatformDetailFields,
  type PlatformDetail,
} from '@/components/games/platform-detail-fields';
import { useImportFromIGDB, useCreateUserGame, useIGDBGameByID } from '@/hooks/use-games';
import { useDateFormat } from '@/hooks';
import { useAllPlatforms } from '@/hooks/use-platforms';
import type { IGDBGameCandidate } from '@/types';
import type { Platform } from '@/types/platform';
import { OwnershipStatus, toGameId } from '@/types';
import { setGameReturn } from '@/lib/game-return';
import { SELECTED_GAME_STORAGE_KEY } from './add';

export const Route = createFileRoute('/_authenticated/games/add/confirm')({
  head: () => ({ meta: [{ title: 'Add Game | Nexorious' }] }),
  component: GameConfirmPage,
});

// ============================================================================
// Types
// ============================================================================

interface GamePreviewProps {
  game: IGDBGameCandidate;
}

// ============================================================================
// Helper Functions
// ============================================================================

/**
 * Format playtime hours to readable string.
 */
function formatPlaytime(hours?: number): string | null {
  if (!hours || hours <= 0) return null;
  if (hours < 1) {
    return `${Math.round(hours * 60)} min`;
  }
  return `${Math.round(hours)} hrs`;
}

/**
 * Check if a platform matches any of the IGDB platforms for a game.
 * Prefers numeric igdb_platform_id matching; falls back to case-insensitive
 * name comparison for platforms that have no IGDB ID assigned.
 */
function isPlatformInIGDB(
  platform: Platform,
  igdbPlatforms: string[],
  igdbPlatformIds?: number[],
): boolean {
  if (platform.igdb_platform_id != null && igdbPlatformIds && igdbPlatformIds.length > 0) {
    return igdbPlatformIds.includes(platform.igdb_platform_id);
  }
  if (!igdbPlatforms || igdbPlatforms.length === 0) return false;
  return igdbPlatforms.some(
    (igdbPlatform) =>
      igdbPlatform.toLowerCase() === platform.display_name.toLowerCase() ||
      igdbPlatform.toLowerCase() === platform.name.toLowerCase(),
  );
}

function getIGDBPlatforms(
  platforms: Platform[],
  igdbPlatforms: string[],
  igdbPlatformIds?: number[],
): Platform[] {
  if (!igdbPlatforms || igdbPlatforms.length === 0) return [];
  return platforms.filter((platform) => isPlatformInIGDB(platform, igdbPlatforms, igdbPlatformIds));
}

function getOtherPlatforms(
  platforms: Platform[],
  igdbPlatforms: string[],
  igdbPlatformIds?: number[],
): Platform[] {
  if (!igdbPlatforms || igdbPlatforms.length === 0) return platforms;
  return platforms.filter(
    (platform) => !isPlatformInIGDB(platform, igdbPlatforms, igdbPlatformIds),
  );
}

// ============================================================================
// Sub-Components
// ============================================================================

function GamePreviewCard({ game }: GamePreviewProps) {
  const { formatDate } = useDateFormat();
  const releaseDate = formatDate(game.release_date, '');
  const mainPlaytime = formatPlaytime(game.howlongtobeat_main);
  const extraPlaytime = formatPlaytime(game.howlongtobeat_extra);
  const completionistPlaytime = formatPlaytime(game.howlongtobeat_completionist);

  return (
    <Card>
      <CardContent className="p-6">
        <div className="flex flex-col sm:flex-row gap-6">
          {/* Cover Art */}
          <div className="relative w-32 h-44 flex-shrink-0 mx-auto sm:mx-0 rounded-lg overflow-hidden bg-muted shadow-md">
            {game.cover_art_url ? (
              <img
                src={game.cover_art_url}
                alt={`${game.title} cover`}
                loading="lazy"
                className="object-cover w-full h-full"
              />
            ) : (
              <div className="h-full w-full flex items-center justify-center">
                <Gamepad2 className="h-12 w-12 text-muted-foreground/50" />
              </div>
            )}
          </div>

          {/* Game Info */}
          <div className="flex-1 space-y-3 min-w-0">
            <div>
              <h2 className="text-2xl font-bold">{game.title}</h2>
              {releaseDate && (
                <div className="flex items-center gap-1.5 text-sm text-muted-foreground mt-1">
                  <Calendar className="h-4 w-4" />
                  <span>{releaseDate}</span>
                </div>
              )}
            </div>

            {/* IGDB Platforms */}
            {game.platforms.length > 0 && (
              <div className="flex items-start gap-2 text-sm">
                <Monitor className="h-4 w-4 text-muted-foreground flex-shrink-0 mt-0.5" />
                <span className="text-muted-foreground">{game.platforms.join(', ')}</span>
              </div>
            )}

            {/* HowLongToBeat Times */}
            {(mainPlaytime || extraPlaytime || completionistPlaytime) && (
              <div className="flex flex-wrap gap-3 text-sm">
                {mainPlaytime && (
                  <div className="flex items-center gap-1.5 bg-muted px-2 py-1 rounded">
                    <Clock className="h-3.5 w-3.5 text-muted-foreground" />
                    <span className="text-muted-foreground">Main:</span>
                    <span className="font-medium">{mainPlaytime}</span>
                  </div>
                )}
                {extraPlaytime && (
                  <div className="flex items-center gap-1.5 bg-muted px-2 py-1 rounded">
                    <Clock className="h-3.5 w-3.5 text-muted-foreground" />
                    <span className="text-muted-foreground">Extra:</span>
                    <span className="font-medium">{extraPlaytime}</span>
                  </div>
                )}
                {completionistPlaytime && (
                  <div className="flex items-center gap-1.5 bg-muted px-2 py-1 rounded">
                    <Clock className="h-3.5 w-3.5 text-muted-foreground" />
                    <span className="text-muted-foreground">100%:</span>
                    <span className="font-medium">{completionistPlaytime}</span>
                  </div>
                )}
              </div>
            )}

            {/* Description */}
            {game.description && (
              <p className="text-sm text-muted-foreground line-clamp-4">{game.description}</p>
            )}
          </div>
        </div>
      </CardContent>
    </Card>
  );
}

interface PlatformSelectionSectionProps {
  platforms: Platform[];
  igdbPlatformNames: string[];
  igdbPlatformIds?: number[];
  selectedPlatforms: PlatformSelection[];
  onChange: (selections: PlatformSelection[]) => void;
  disabled?: boolean;
}

function PlatformSelectionSection({
  platforms,
  igdbPlatformNames,
  igdbPlatformIds,
  selectedPlatforms,
  onChange,
  disabled = false,
}: PlatformSelectionSectionProps) {
  const [showOtherPlatforms, setShowOtherPlatforms] = React.useState(false);

  // Filter platforms based on IGDB data
  const igdbPlatforms = React.useMemo(
    () => getIGDBPlatforms(platforms, igdbPlatformNames, igdbPlatformIds),
    [platforms, igdbPlatformNames, igdbPlatformIds],
  );
  const otherPlatforms = React.useMemo(
    () => getOtherPlatforms(platforms, igdbPlatformNames, igdbPlatformIds),
    [platforms, igdbPlatformNames, igdbPlatformIds],
  );

  const hasIGDBPlatforms = igdbPlatforms.length > 0;
  const hasOtherPlatforms = otherPlatforms.length > 0;

  // If no IGDB platforms found, show all platforms
  if (!hasIGDBPlatforms) {
    return (
      <Card>
        <CardHeader>
          <CardTitle className="text-lg flex items-center gap-2">
            <Monitor className="h-5 w-5" />
            Select Your Platforms
          </CardTitle>
          <p className="text-sm text-muted-foreground">
            Choose which platforms you own this game on (optional)
          </p>
        </CardHeader>
        <CardContent>
          {platforms.length > 0 ? (
            <PlatformSelectorCompact
              selectedPlatforms={selectedPlatforms}
              availablePlatforms={platforms}
              onChange={onChange}
              disabled={disabled}
            />
          ) : (
            <div className="text-center py-8 text-muted-foreground">
              <Monitor className="w-12 h-12 mx-auto mb-4 text-muted-foreground/50" />
              <p className="text-sm">No platforms available</p>
            </div>
          )}
        </CardContent>
      </Card>
    );
  }

  return (
    <Card>
      <CardHeader>
        <CardTitle className="text-lg flex items-center gap-2">
          <Monitor className="h-5 w-5" />
          Select Your Platforms
        </CardTitle>
        <p className="text-sm text-muted-foreground">
          Choose which platforms you own this game on (optional)
        </p>
      </CardHeader>
      <CardContent className="space-y-6">
        {/* IGDB Platforms - Available for this game */}
        <div className="space-y-3">
          <div className="flex items-center gap-2 text-sm font-medium text-green-600 dark:text-green-400">
            <Gamepad2 className="h-4 w-4" />
            <span>Available on these platforms</span>
          </div>
          <PlatformSelectorCompact
            selectedPlatforms={selectedPlatforms}
            availablePlatforms={igdbPlatforms}
            onChange={onChange}
            disabled={disabled}
          />
        </div>

        {/* Other Platforms - Collapsible */}
        {hasOtherPlatforms && (
          <div className="space-y-3 pt-2 border-t">
            <button
              type="button"
              onClick={() => setShowOtherPlatforms(!showOtherPlatforms)}
              className="flex items-center gap-2 text-sm font-medium text-muted-foreground hover:text-foreground transition-colors w-full"
            >
              <Monitor className="h-4 w-4" />
              <span>Other platforms ({otherPlatforms.length})</span>
              <span className="ml-auto text-xs">{showOtherPlatforms ? '▼' : '▶'}</span>
            </button>
            {showOtherPlatforms && (
              <PlatformSelectorCompact
                selectedPlatforms={selectedPlatforms}
                availablePlatforms={otherPlatforms}
                onChange={onChange}
                disabled={disabled}
              />
            )}
          </div>
        )}
      </CardContent>
    </Card>
  );
}

const DEFAULT_PLATFORM_DETAIL: PlatformDetail = {
  ownershipStatus: OwnershipStatus.OWNED,
  acquiredDate: '',
  hoursPlayed: 0,
};

/** Human label for a selected row, e.g. "Steam / Windows". */
function selectionLabel(platforms: Platform[], selection: PlatformSelection): string {
  const platform = platforms.find((p) => p.name === selection.platform);
  if (!platform) return selection.platform;
  const storefront = platform.storefronts?.find((sf) => sf.name === selection.storefront);
  return storefront
    ? `${platform.display_name} / ${storefront.display_name}`
    : platform.display_name;
}

interface PlatformDetailsSectionProps {
  platforms: Platform[];
  selectedPlatforms: PlatformSelection[];
  details: Record<string, PlatformDetail>;
  onChange: (key: string, detail: PlatformDetail) => void;
  disabled?: boolean;
}

/**
 * Collapsed-by-default section letting the user set ownership/acquired/hours for
 * each platform chosen above. Reuses the edit page's per-platform detail card so
 * the two flows stay consistent. Hidden until at least one platform is selected.
 */
function PlatformDetailsSection({
  platforms,
  selectedPlatforms,
  details,
  onChange,
  disabled = false,
}: PlatformDetailsSectionProps) {
  const [open, setOpen] = React.useState(false);
  const active = selectedPlatforms.filter((s) => s.platform);

  if (active.length === 0) return null;

  return (
    <Card>
      <CardHeader>
        <button
          type="button"
          onClick={() => setOpen(!open)}
          disabled={disabled}
          className="flex items-center gap-2 text-left w-full"
        >
          <CardTitle className="text-lg flex items-center gap-2">
            <Clock className="h-5 w-5" />
            Ownership &amp; playtime (optional)
          </CardTitle>
          <span className="ml-auto text-xs text-muted-foreground">{open ? '▼' : '▶'}</span>
        </button>
        <p className="text-sm text-muted-foreground">
          Set ownership, acquired date, and hours per platform. You can also do this later from the
          game&apos;s edit page.
        </p>
      </CardHeader>
      {open && (
        <CardContent className="space-y-4">
          {active.map((s) => (
            <PlatformDetailFields
              key={s.key}
              label={selectionLabel(platforms, s)}
              value={details[s.key] ?? DEFAULT_PLATFORM_DETAIL}
              onChange={(next) => onChange(s.key, next)}
              disabled={disabled}
            />
          ))}
        </CardContent>
      )}
    </Card>
  );
}

function ConfirmPageSkeleton() {
  return (
    <div className="space-y-6">
      {/* Header Skeleton */}
      <div className="flex items-center gap-4">
        <Skeleton className="h-10 w-10 rounded-md" />
        <div>
          <Skeleton className="h-8 w-48" />
          <Skeleton className="h-4 w-64 mt-2" />
        </div>
      </div>

      {/* Game Preview Skeleton */}
      <Card>
        <CardContent className="p-6">
          <div className="flex flex-col sm:flex-row gap-6">
            <Skeleton className="w-32 h-44 rounded-lg mx-auto sm:mx-0" />
            <div className="flex-1 space-y-3">
              <Skeleton className="h-8 w-64" />
              <Skeleton className="h-4 w-40" />
              <Skeleton className="h-4 w-80" />
              <div className="flex gap-3">
                <Skeleton className="h-6 w-24" />
                <Skeleton className="h-6 w-24" />
              </div>
              <Skeleton className="h-20 w-full" />
            </div>
          </div>
        </CardContent>
      </Card>

      {/* Platform Selection Skeleton */}
      <Card>
        <CardHeader>
          <Skeleton className="h-6 w-48" />
        </CardHeader>
        <CardContent>
          <div className="space-y-2">
            <Skeleton className="h-14 w-full" />
            <Skeleton className="h-14 w-full" />
            <Skeleton className="h-14 w-full" />
          </div>
        </CardContent>
      </Card>

      {/* Action Buttons Skeleton */}
      <div className="flex justify-end gap-3">
        <Skeleton className="h-10 w-24" />
        <Skeleton className="h-10 w-40" />
      </div>
    </div>
  );
}

function ErrorState({ message, onBack }: { message: string; onBack: () => void }) {
  return (
    <div className="text-center py-12">
      <div className="mx-auto max-w-md">
        <AlertCircle className="h-12 w-12 text-destructive mx-auto" />
        <h3 className="mt-4 text-lg font-medium">Unable to load game</h3>
        <p className="mt-2 text-sm text-muted-foreground">{message}</p>
        <div className="mt-6">
          <Button onClick={onBack}>
            <ArrowLeft className="mr-2 h-4 w-4" />
            Back to Search
          </Button>
        </div>
      </div>
    </div>
  );
}

// ============================================================================
// Main Component
// ============================================================================

function GameConfirmPage() {
  const navigate = useNavigate();
  const search = useSearch({ strict: false }) as Record<string, string>;

  // Get IGDB ID from query params
  const igdbIdParam = search['igdb_id'];
  const igdbId = React.useMemo(() => {
    if (!igdbIdParam) return null;
    try {
      return toGameId(igdbIdParam);
    } catch {
      return null;
    }
  }, [igdbIdParam]);

  const catalogueProvider = search['catalogue_provider'];
  const [selectedCatalogueCandidate] = React.useState<any>(() => {
    if (!catalogueProvider) return null;
    try {
      const stored = sessionStorage.getItem(SELECTED_GAME_STORAGE_KEY);
      if (!stored) return null;
      const candidate = JSON.parse(stored);
      if (candidate.provider !== catalogueProvider) return null;
      return candidate;
    } catch { return null; }
  });

  const [selectedReleaseId, setSelectedReleaseId] = React.useState<string>(() => selectedCatalogueCandidate?.releases?.[0]?.id ?? '');

  // Destination toggle: add to Library (default) or Wishlist
  const [destination, setDestination] = React.useState<'library' | 'wishlist'>('library');

  // State for platform selection and game data
  const [selectedPlatforms, setSelectedPlatforms] = React.useState<PlatformSelection[]>([]);
  // Optional per-platform ownership/acquired/hours, keyed by the selection row key.
  const [platformDetails, setPlatformDetails] = React.useState<Record<string, PlatformDetail>>({});
  const [isSubmitting, setIsSubmitting] = React.useState(false);

  // Read game data from sessionStorage on first render — lazy initializer avoids an effect.
  // igdbId is already computed by useMemo above, so it is in scope here.
  const [game] = React.useState<IGDBGameCandidate | null>(() => {
    if (selectedCatalogueCandidate) {
      return {
        igdb_id: 0, igdb_slug: '', title: selectedCatalogueCandidate.title,
        release_date: selectedCatalogueCandidate.release_date ?? null,
        cover_art_url: selectedCatalogueCandidate.artwork_url ?? null,
        description: selectedCatalogueCandidate.description ?? null,
        platforms: selectedCatalogueCandidate.platforms ?? [], platform_ids: [],
        howlongtobeat_main: null, howlongtobeat_extra: null, howlongtobeat_completionist: null,
        user_game_id: null, user_game_is_wishlisted: null,
      } as unknown as IGDBGameCandidate;
    }
    if (!igdbId) return null;
    try {
      const storedGame = sessionStorage.getItem(SELECTED_GAME_STORAGE_KEY);
      if (storedGame) {
        const parsedGame = JSON.parse(storedGame) as IGDBGameCandidate;
        // Use Number() to ensure consistent comparison (JSON parse gives plain number)
        if (Number(parsedGame.igdb_id) === Number(igdbId)) {
          sessionStorage.removeItem(SELECTED_GAME_STORAGE_KEY);
          return parsedGame;
        }
      }
    } catch {
      // fall through — gameLoadError will report the issue
    }
    return null;
  });

  // Fallback: fetch from API when sessionStorage is empty (e.g. page reload)
  const { data: igdbResults, isLoading: isIGDBLoading } = useIGDBGameByID(
    game === null && igdbId !== null ? Number(igdbId) : null,
  );
  const resolvedGame = game ?? igdbResults?.[0] ?? null;

  // Derive error message rather than storing it in state
  const gameLoadError = React.useMemo<string | null>(() => {
    if (!igdbId && !selectedCatalogueCandidate) return 'No game selected. Please search again.';
    if (!isIGDBLoading && !resolvedGame)
      return 'Game data not found. Please search for the game again.';
    return null;
  }, [igdbId, selectedCatalogueCandidate, isIGDBLoading, resolvedGame]);

  // Fetch available platforms
  const { data: platforms, isLoading: isPlatformsLoading } = useAllPlatforms();

  // Mutations
  const importFromIGDB = useImportFromIGDB();
  const createUserGame = useCreateUserGame();

  // Show loading while platforms or game data are still being fetched
  const isLoading = isPlatformsLoading || isIGDBLoading;

  const handleBack = () => {
    navigate({ to: '/games/add' });
  };

  const attachSelectedRelease = async (userGameId: string, gameId: number) => {
    if (!selectedCatalogueCandidate || !selectedReleaseId) return;
    try {
      await api.post('/games/catalogue/collection-release', {
        user_game_id: userGameId,
        game_id: gameId,
        provider: selectedCatalogueCandidate.provider,
        external_release_id: selectedReleaseId,
      });
    } catch {
      toast.warning('Game added, but its selected physical edition could not be linked.');
    }
  };

  const handleSubmit = async () => {
    if ((!igdbId && !selectedCatalogueCandidate) || !resolvedGame) {
      toast.error('No game selected');
      return;
    }

    setIsSubmitting(true);

    try {
      // Step 1: Import the game from IGDB (this ensures it exists in our database)
      const importedGame = selectedCatalogueCandidate
        ? { id: toGameId(String((await api.post<{ game_id: number }>('/games/catalogue/import', { candidate: selectedCatalogueCandidate })).game_id)) }
        : await importFromIGDB.mutateAsync({ igdbId: igdbId!, downloadCoverArt: true });

      if (destination === 'wishlist') {
        // Wishlist path: no platforms, set isWishlisted flag
        const userGame = await createUserGame.mutateAsync({
          gameId: importedGame.id,
          isWishlisted: true,
        });
        await attachSelectedRelease(userGame.id, importedGame.id);
        sessionStorage.removeItem(SELECTED_GAME_STORAGE_KEY);

        toast.success(`Added "${resolvedGame.title}" to your wishlist!`);
        navigate({ to: '/wishlist' });
      } else {
        // Library path: existing behavior unchanged
        const userGame = await createUserGame.mutateAsync({
          gameId: importedGame.id,
          platforms: selectedPlatforms.map((p) => {
            const detail = platformDetails[p.key];
            return {
              platform: p.platform,
              storefront: p.storefront,
              ownershipStatus: detail?.ownershipStatus,
              acquiredDate: detail?.acquiredDate || undefined,
              hoursPlayed: detail?.hoursPlayed || undefined,
            };
          }),
        });

        await attachSelectedRelease(userGame.id, importedGame.id);
        sessionStorage.removeItem(SELECTED_GAME_STORAGE_KEY);

        toast.success(`Added "${resolvedGame.title}" to your library!`);

        // Navigate to the newly created user game. Reset the back-referrer to
        // the games list so a stale prior referrer doesn't leak into the new
        // game's detail page.
        setGameReturn({ to: '/games', label: 'Games' });
        navigate({ to: '/games/$id', params: { id: userGame.id } });
      }
    } catch (error) {
      const message = error instanceof Error ? error.message : 'Failed to add game';
      toast.error(message);
      setIsSubmitting(false);
    }
  };

  // Loading state (includes hydration)
  if (isLoading) {
    return <ConfirmPageSkeleton />;
  }

  // Error state - game not found
  if (gameLoadError || !resolvedGame) {
    return (
      <ErrorState
        message={
          gameLoadError ?? 'The selected game could not be found. Please try searching again.'
        }
        onBack={handleBack}
      />
    );
  }

  return (
    <div className="space-y-6 max-w-3xl mx-auto">
      {/* Page header with back button */}
      <div className="flex items-center gap-4">
        <Button variant="ghost" size="icon" asChild>
          <Link to="/games/add">
            <ArrowLeft className="h-4 w-4" />
            <span className="sr-only">Back to search</span>
          </Link>
        </Button>
        <div>
          <h1 className="text-2xl font-bold">Confirm Game</h1>
          <p className="text-muted-foreground">
            {destination === 'library'
              ? 'Review the game details and select your platforms'
              : 'Review the game details before adding to your wishlist'}
          </p>
        </div>
      </div>

      {/* Game Preview Card */}
      <GamePreviewCard game={resolvedGame} />
      {selectedCatalogueCandidate?.source_url && (
        <p className="text-sm text-muted-foreground">
          Catalogue source: <a className="underline" href={selectedCatalogueCandidate.source_url} target="_blank" rel="noreferrer">{selectedCatalogueCandidate.provider}</a>
        </p>
      )}

      {selectedCatalogueCandidate?.releases?.length > 0 && (
        <Card>
          <CardHeader>
            <CardTitle className="text-lg">Choose the physical release</CardTitle>
            <p className="text-sm text-muted-foreground">
              Select the regional/platform edition you own. The selected edition will be linked to this collection entry.
            </p>
          </CardHeader>
          <CardContent>
            <select
              className="w-full rounded-md border bg-background p-2"
              value={selectedReleaseId}
              onChange={(event) => setSelectedReleaseId(event.target.value)}
              disabled={isSubmitting}
            >
              {selectedCatalogueCandidate.releases.map((release: {id:string;platform?:string;region?:string;country?:string;release_date?:string;label?:string}) => (
                <option key={release.id} value={release.id}>
                  {[release.region, release.country, release.platform, release.release_date].filter(Boolean).join(' · ') || release.label || release.id}
                </option>
              ))}
            </select>
          </CardContent>
        </Card>
      )}

      {/* Destination toggle */}
      <div className="flex gap-2" role="group" aria-label="Add destination">
        <Button
          type="button"
          variant={destination === 'library' ? 'default' : 'outline'}
          onClick={() => setDestination('library')}
          disabled={isSubmitting}
          aria-pressed={destination === 'library'}
        >
          Library
        </Button>
        <Button
          type="button"
          variant={destination === 'wishlist' ? 'default' : 'outline'}
          onClick={() => setDestination('wishlist')}
          disabled={isSubmitting}
          aria-pressed={destination === 'wishlist'}
        >
          Wishlist
        </Button>
      </div>

      {destination === 'library' ? (
        <>
          {/* Platform Selection */}
          <PlatformSelectionSection
            platforms={platforms ?? []}
            igdbPlatformNames={resolvedGame.platforms}
            igdbPlatformIds={resolvedGame.platform_ids}
            selectedPlatforms={selectedPlatforms}
            onChange={setSelectedPlatforms}
            disabled={isSubmitting}
          />

          {/* Optional per-platform ownership/playtime details */}
          <PlatformDetailsSection
            platforms={platforms ?? []}
            selectedPlatforms={selectedPlatforms}
            details={platformDetails}
            onChange={(key, detail) => setPlatformDetails((prev) => ({ ...prev, [key]: detail }))}
            disabled={isSubmitting}
          />
        </>
      ) : (
        <p className="text-sm text-muted-foreground">
          Wishlisted games have no platforms yet — you&apos;ll choose them when you move the game to
          your library.
        </p>
      )}

      {/* Action Buttons */}
      <div className="flex justify-end gap-3 pt-2">
        <Button variant="outline" onClick={handleBack} disabled={isSubmitting}>
          Cancel
        </Button>
        <Button onClick={handleSubmit} disabled={isSubmitting}>
          {isSubmitting ? (
            <>
              <Loader2 className="mr-2 h-4 w-4 animate-spin" />
              {destination === 'wishlist' ? 'Adding to Wishlist...' : 'Adding to Library...'}
            </>
          ) : (
            <>
              <Plus className="mr-2 h-4 w-4" />
              {destination === 'wishlist' ? 'Add to Wishlist' : 'Add to Library'}
            </>
          )}
        </Button>
      </div>
    </div>
  );
}
